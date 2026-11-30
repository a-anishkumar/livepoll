package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/livepoll/backend/internal/repository"
	"github.com/livepoll/backend/internal/services"
	"github.com/livepoll/backend/internal/validation"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Hub manages all active WebSocket connections grouped by poll ID.
// It subscribes to Redis Pub/Sub and fans out updates to connected clients.
type Hub struct {
	mu             sync.RWMutex
	rooms          map[string]map[*Client]struct{} // pollID -> set of clients
	redis          *repository.RedisRepo
	allowedOrigins map[string]bool
	upgrader       websocket.Upgrader
}

// Client represents one connected browser.
type Client struct {
	connID string
	pollID string
	userID string
	fp     string
	conn   *websocket.Conn
	send   chan []byte
}

// NewHub creates a Hub and starts the Redis subscriber goroutine.
func NewHub(redis *repository.RedisRepo, subClient *redis.Client, corsOrigins []string) *Hub {
	allowed := make(map[string]bool, len(corsOrigins))
	for _, o := range corsOrigins {
		allowed[strings.TrimRight(o, "/")] = true
	}

	h := &Hub{
		rooms:          make(map[string]map[*Client]struct{}),
		redis:          redis,
		allowedOrigins: allowed,
	}

	h.upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			if origin == "" {
				// Allow non-browser clients (e.g. k6 load tests / CLI tools)
				return true
			}
			return h.allowedOrigins[origin]
		},
		HandshakeTimeout: 10 * time.Second,
		ReadBufferSize:   256,
		WriteBufferSize:  4096,
	}

	go h.subscribeRedis(subClient)
	return h
}

// ServeWS upgrades the HTTP connection and registers the client.
func (h *Hub) ServeWS(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog.Warn("ws upgrade failed", "err", err)
		return
	}

	uid := ""
	if v, ok := c.Get("userID"); ok {
		if s, ok := v.(string); ok {
			uid = s
		}
	}

	client := &Client{
		connID: primitive.NewObjectID().Hex(),
		pollID: pollID,
		userID: uid,
		fp:     services.VoterFingerprint(pollID, c.ClientIP(), c.GetHeader("User-Agent")),
		conn:   conn,
		send:   make(chan []byte, 32),
	}

	h.register(client)

	// Register presence in Redis ZSET
	viewers, _ := h.redis.AddViewer(c.Request.Context(), pollID, client.connID)
	h.broadcastViewers(pollID, viewers)

	go client.writePump(h)
	client.readPump(h) // blocks until disconnected
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[c.pollID] == nil {
		h.rooms[c.pollID] = make(map[*Client]struct{})
	}
	h.rooms[c.pollID][c] = struct{}{}
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.rooms[c.pollID]; ok {
		delete(room, c)
		if len(room) == 0 {
			delete(h.rooms, c.pollID)
		}
	}
	close(c.send)
}

func (h *Hub) broadcast(pollID string, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.rooms[pollID] {
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (h *Hub) broadcastEvent(ctx context.Context, event repository.PollUpdateEvent) {
	if event.EventType == "deleted" {
		msg, _ := json.Marshal(map[string]interface{}{
			"type":    "deleted",
			"poll_id": event.PollID,
		})
		h.broadcast(event.PollID, msg)
		return
	}

	if event.EventType == "status" {
		msg, _ := json.Marshal(map[string]interface{}{
			"type":        "status",
			"poll_id":     event.PollID,
			"status":      event.Status,
			"counts":      event.Counts,
			"total_votes": event.TotalVotes,
			"viewers_now": event.ViewersNow,
		})
		h.broadcast(event.PollID, msg)
		return
	}

	// Standard vote update: enforce hide_results on active polls per-client
	fullMsg, err := json.Marshal(map[string]interface{}{
		"type":        "update",
		"poll_id":     event.PollID,
		"counts":      event.Counts,
		"total_votes": event.TotalVotes,
		"viewers_now": event.ViewersNow,
	})
	if err != nil {
		return
	}

	if !event.HideResults || event.Status != "active" {
		h.broadcast(event.PollID, fullMsg)
		return
	}

	redactedMsg, _ := json.Marshal(map[string]interface{}{
		"type":           "update",
		"poll_id":        event.PollID,
		"results_hidden": true,
		"viewers_now":    event.ViewersNow,
	})

	h.mu.RLock()
	clients := make([]*Client, 0, len(h.rooms[event.PollID]))
	for c := range h.rooms[event.PollID] {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		canSee := c.userID != "" && c.userID == event.CreatorID
		if !canSee {
			if voted, err := h.redis.HasVoter(ctx, event.PollID, c.fp); err == nil && voted {
				canSee = true
			}
		}
		payload := redactedMsg
		if canSee {
			payload = fullMsg
		}
		select {
		case c.send <- payload:
		default:
		}
	}
}

func (h *Hub) broadcastViewers(pollID string, viewers int64) {
	msg, _ := json.Marshal(map[string]interface{}{
		"type":        "viewers",
		"viewers_now": viewers,
		"poll_id":     pollID,
	})
	h.broadcast(pollID, msg)
}

func (h *Hub) subscribeRedis(rdb *redis.Client) {
	ctx := context.Background()
	for {
		pubsub := rdb.PSubscribe(ctx, "poll:*:updates")
		ch := pubsub.Channel()
		slog.Info("redis pubsub: subscribed to poll:*:updates")

		for msg := range ch {
			var event repository.PollUpdateEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				slog.Warn("pubsub unmarshal error", "err", err)
				continue
			}
			h.broadcastEvent(ctx, event)
		}

		slog.Warn("redis pubsub disconnected, reconnecting in 2s...")
		pubsub.Close()
		time.Sleep(2 * time.Second)
	}
}

func (c *Client) readPump(h *Hub) {
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		viewers, _ := h.redis.RemoveViewer(ctx, c.pollID, c.connID)
		h.broadcastViewers(c.pollID, viewers)
		h.unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(512)
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func (c *Client) writePump(h *Hub) {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			// Refresh Redis ZSET presence heartbeat on each ping interval
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, _ = h.redis.RefreshViewer(ctx, c.pollID, c.connID)
			cancel()

			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

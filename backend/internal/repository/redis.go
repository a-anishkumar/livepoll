package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisRepo wraps a Redis client and exposes poll-specific operations.
type RedisRepo struct {
	client *redis.Client
}

// NewRedisOptions builds *redis.Options supporting both host:port and redis:// / rediss:// URLs (e.g. Upstash).
func NewRedisOptions(addr, password string, db int) (*redis.Options, error) {
	if strings.HasPrefix(addr, "redis://") || strings.HasPrefix(addr, "rediss://") {
		opts, err := redis.ParseURL(addr)
		if err != nil {
			return nil, fmt.Errorf("parse redis url: %w", err)
		}
		if password != "" && opts.Password == "" {
			opts.Password = password
		}
		return opts, nil
	}
	return &redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	}, nil
}

// NewRedisRepo connects to Redis and verifies the connection.
func NewRedisRepo(ctx context.Context, addr, password string, db int) (*RedisRepo, error) {
	opts, err := NewRedisOptions(addr, password, db)
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = 5 * time.Second
	opts.ReadTimeout = 3 * time.Second
	opts.WriteTimeout = 3 * time.Second

	rdb := redis.NewClient(opts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &RedisRepo{client: rdb}, nil
}

// Client exposes the raw Redis client for Pub/Sub subscriptions.
func (r *RedisRepo) Client() *redis.Client { return r.client }

// ---- Live vote counts (Redis HASH) ----
// Key: poll:{pollID}:counts   Field: optionID   Value: count

func pollCountsKey(pollID string) string { return fmt.Sprintf("poll:%s:counts", pollID) }

// IncrCount atomically increments the count for one option and returns
// all current counts for the poll.
func (r *RedisRepo) IncrCount(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error) {
	pipe := r.client.Pipeline()
	for _, oid := range optionIDs {
		pipe.HIncrBy(ctx, pollCountsKey(pollID), oid, 1)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("redis IncrCount: %w", err)
	}
	return r.GetCounts(ctx, pollID)
}

// GetCounts returns all option counts for a poll.
func (r *RedisRepo) GetCounts(ctx context.Context, pollID string) (map[string]int64, error) {
	raw, err := r.client.HGetAll(ctx, pollCountsKey(pollID)).Result()
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(raw))
	for k, v := range raw {
		counts[k], _ = strconv.ParseInt(v, 10, 64)
	}
	return counts, nil
}

// SetCounts overwrites the counts hash (used during cold-start rebuild).
func (r *RedisRepo) SetCounts(ctx context.Context, pollID string, counts map[string]int64) error {
	if len(counts) == 0 {
		return nil
	}
	fields := make(map[string]interface{}, len(counts))
	for k, v := range counts {
		fields[k] = v
	}
	return r.client.HMSet(ctx, pollCountsKey(pollID), fields).Err()
}

// ---- Duplicate-vote prevention (Redis SET NX) ----
// Key: poll:{pollID}:voter:{fingerprint}

func voterKey(pollID, fingerprint string) string {
	return fmt.Sprintf("poll:%s:voter:%s", pollID, fingerprint)
}

// SetVoterNX atomically marks a voter as having voted. Returns true if the
// entry was newly set (first vote), false if already existed (duplicate).
// ttl is typically the poll expiry duration; use 7 days as a fallback.
func (r *RedisRepo) SetVoterNX(ctx context.Context, pollID, fingerprint string, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return r.client.SetNX(ctx, voterKey(pollID, fingerprint), "1", ttl).Result()
}

// HasVoter reports whether this voter fingerprint is recorded in Redis.
func (r *RedisRepo) HasVoter(ctx context.Context, pollID, fingerprint string) (bool, error) {
	n, err := r.client.Exists(ctx, voterKey(pollID, fingerprint)).Result()
	return n > 0, err
}

// DeleteVoter removes a voter dedupe key (used to roll back on DB write failure).
func (r *RedisRepo) DeleteVoter(ctx context.Context, pollID, fingerprint string) error {
	return r.client.Del(ctx, voterKey(pollID, fingerprint)).Err()
}

// DeletePollKeys removes Redis state associated with a deleted poll.
func (r *RedisRepo) DeletePollKeys(ctx context.Context, pollID string) error {
	keys := []string{pollCountsKey(pollID), presenceKey(pollID)}
	var cursor uint64
	pattern := fmt.Sprintf("poll:%s:voter:*", pollID)
	for {
		batch, next, err := r.client.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			break
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return r.client.Del(ctx, keys...).Err()
}

// ---- Presence tracking (Redis ZSET with heartbeat TTL) ----
// Key: poll:{pollID}:presence   Member: connID   Score: unix timestamp

const presenceTTL = 75 * time.Second

func presenceKey(pollID string) string { return fmt.Sprintf("poll:%s:presence", pollID) }

func (r *RedisRepo) AddViewer(ctx context.Context, pollID, connID string) (int64, error) {
	return r.RefreshViewer(ctx, pollID, connID)
}

func (r *RedisRepo) RefreshViewer(ctx context.Context, pollID, connID string) (int64, error) {
	now := float64(time.Now().Unix())
	staleBefore := fmt.Sprintf("%d", time.Now().Add(-presenceTTL).Unix())
	key := presenceKey(pollID)

	pipe := r.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, key, "-inf", staleBefore)
	pipe.ZAdd(ctx, key, redis.Z{Score: now, Member: connID})
	pipe.Expire(ctx, key, 2*presenceTTL)
	card := pipe.ZCard(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return card.Val(), nil
}

func (r *RedisRepo) RemoveViewer(ctx context.Context, pollID, connID string) (int64, error) {
	staleBefore := fmt.Sprintf("%d", time.Now().Add(-presenceTTL).Unix())
	key := presenceKey(pollID)

	pipe := r.client.Pipeline()
	pipe.ZRem(ctx, key, connID)
	pipe.ZRemRangeByScore(ctx, key, "-inf", staleBefore)
	card := pipe.ZCard(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return card.Val(), nil
}

func (r *RedisRepo) GetViewers(ctx context.Context, pollID string) (int64, error) {
	staleBefore := fmt.Sprintf("%d", time.Now().Add(-presenceTTL).Unix())
	key := presenceKey(pollID)

	pipe := r.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, key, "-inf", staleBefore)
	card := pipe.ZCard(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return card.Val(), nil
}

// ---- Pub/Sub ----
// Channel: poll:{pollID}:updates

func PollUpdateChannel(pollID string) string {
	return fmt.Sprintf("poll:%s:updates", pollID)
}

// PollUpdateEvent is the payload published on vote, close, or delete.
type PollUpdateEvent struct {
	EventType   string           `json:"event_type"` // "update" | "status" | "deleted"
	PollID      string           `json:"poll_id"`
	Status      string           `json:"status,omitempty"`
	HideResults bool             `json:"hide_results,omitempty"`
	CreatorID   string           `json:"creator_id,omitempty"`
	Counts      map[string]int64 `json:"counts,omitempty"`
	TotalVotes  int64            `json:"total_votes"`
	ViewersNow  int64            `json:"viewers_now"`
}

func (r *RedisRepo) PublishUpdate(ctx context.Context, event PollUpdateEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return r.client.Publish(ctx, PollUpdateChannel(event.PollID), payload).Err()
}

// ---- Rate limiting (sliding window counter) ----
// Key: ratelimit:vote:{ip}

func rateLimitKey(ip string) string { return fmt.Sprintf("ratelimit:vote:%s", ip) }

// CheckVoteRateLimit returns true if the IP is within the allowed votes/minute.
func (r *RedisRepo) CheckVoteRateLimit(ctx context.Context, ip string, limitPerMinute int) (bool, error) {
	key := rateLimitKey(ip)
	pipe := r.client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, err
	}
	return incr.Val() <= int64(limitPerMinute), nil
}

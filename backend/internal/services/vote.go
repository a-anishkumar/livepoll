package services

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"time"

	"github.com/livepoll/backend/internal/models"
	"github.com/livepoll/backend/internal/repository"
	"github.com/livepoll/backend/internal/validation"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// VoteMongoStore defines the MongoDB operations required by VoteService.
type VoteMongoStore interface {
	GetPoll(ctx context.Context, id primitive.ObjectID) (*models.Poll, error)
	UpdatePollStatus(ctx context.Context, id primitive.ObjectID, status models.PollStatus) error
	CreateVote(ctx context.Context, v *models.Vote) error
	IncrementPollTotalVotes(ctx context.Context, pollID primitive.ObjectID, by int64) (int64, error)
	GetVoteCountsForPoll(ctx context.Context, pollID primitive.ObjectID) (map[string]int64, error)
}

// VoteRedisStore defines the Redis operations required by VoteService.
type VoteRedisStore interface {
	CheckVoteRateLimit(ctx context.Context, ip string, limitPerMinute int) (bool, error)
	SetVoterNX(ctx context.Context, pollID, fingerprint string, ttl time.Duration) (bool, error)
	DeleteVoter(ctx context.Context, pollID, fingerprint string) error
	IncrCount(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error)
	GetViewers(ctx context.Context, pollID string) (int64, error)
	PublishUpdate(ctx context.Context, event repository.PollUpdateEvent) error
}

// VoteService handles vote submission, deduplication, and count updates.
type VoteService struct {
	mongo           VoteMongoStore
	redis           VoteRedisStore
	rateLimitPerMin int
}

// NewVoteService creates a VoteService.
func NewVoteService(mongo VoteMongoStore, redis VoteRedisStore, rateLimitPerMin int) *VoteService {
	return &VoteService{mongo: mongo, redis: redis, rateLimitPerMin: rateLimitPerMin}
}

// CastVoteResult holds the result of a successful vote including live counts.
type CastVoteResult struct {
	PollID     string           `json:"poll_id"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"total_votes"`
	ViewersNow int64            `json:"viewers_now"`
}

// CastVote processes a vote for a poll:
//  1. Rate-limit by IP.
//  2. Validate poll exists and is active.
//  3. Validate option IDs.
//  4. Redis SETNX deduplication fast-path.
//  5. Write to MongoDB (unique index is the safety net; rolls back Redis lock on transient DB error).
//  6. HINCRBY Redis counts.
//  7. PUBLISH update event to Redis Pub/Sub.
func (s *VoteService) CastVote(ctx context.Context, pollID, ip, userAgent string, optionIDs []string) (*CastVoteResult, error) {
	// 1. Rate limit
	allowed, err := s.redis.CheckVoteRateLimit(ctx, ip, s.rateLimitPerMin)
	if err != nil {
		slog.Warn("rate limit check failed", "err", err)
		// Allow on Redis error (fail open)
	} else if !allowed {
		return nil, errRateLimited
	}

	// 2. Fetch poll
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, repository.ErrNotFound
	}
	poll, err := s.mongo.GetPoll(ctx, oid)
	if err != nil {
		return nil, err
	}

	// Check poll is accepting votes
	if poll.Status == models.PollStatusClosed {
		return nil, errPollClosed
	}
	if poll.Status == models.PollStatusExpired {
		return nil, errPollExpired
	}
	if poll.ExpiresAt != nil && poll.ExpiresAt.Before(time.Now()) {
		_ = s.mongo.UpdatePollStatus(ctx, oid, models.PollStatusExpired)
		return nil, errPollExpired
	}

	// 3. Validate option IDs against poll
	validIDs := make([]string, len(poll.Options))
	for i, o := range poll.Options {
		validIDs[i] = o.ID
	}
	req := &validation.CastVoteRequest{OptionIDs: optionIDs}
	if err = validation.ValidateCastVote(req, string(poll.Type), validIDs); err != nil {
		return nil, err
	}

	// 4. Voter fingerprint = SHA-256(pollID + IP + UserAgent) for privacy
	fp := VoterFingerprint(pollID, ip, userAgent)

	// Compute TTL for voter dedup key
	var ttl time.Duration
	if poll.ExpiresAt != nil {
		ttl = time.Until(*poll.ExpiresAt)
	}

	redisLocked := false
	ok, err := s.redis.SetVoterNX(ctx, pollID, fp, ttl)
	if err != nil {
		slog.Warn("redis SetVoterNX failed", "err", err)
		// Fall through — Mongo unique index will catch duplicates
	} else if !ok {
		return nil, repository.ErrAlreadyVoted
	} else {
		redisLocked = true
	}

	// 5. Write to MongoDB
	vote := &models.Vote{
		PollID:           oid,
		VoterFingerprint: fp,
		OptionIDs:        optionIDs,
	}
	if err = s.mongo.CreateVote(ctx, vote); err != nil {
		if err == repository.ErrAlreadyVoted {
			return nil, repository.ErrAlreadyVoted
		}
		// Roll back Redis lock if Mongo write failed for a non-duplicate reason
		if redisLocked {
			_ = s.redis.DeleteVoter(ctx, pollID, fp)
		}
		return nil, fmt.Errorf("persist vote: %w", err)
	}

	// 6. Atomically increment Mongo total_votes (1 ballot per voter)
	total, incErr := s.mongo.IncrementPollTotalVotes(ctx, oid, 1)

	// 7. HINCRBY Redis counts
	counts, err := s.redis.IncrCount(ctx, pollID, optionIDs)
	if err != nil {
		slog.Warn("redis IncrCount failed", "err", err)
		counts, _ = s.mongo.GetVoteCountsForPoll(ctx, oid)
	}

	if incErr != nil {
		total = sumCounts(counts)
	}
	viewers, _ := s.redis.GetViewers(ctx, pollID)

	// 8. Publish update event
	event := repository.PollUpdateEvent{
		EventType:   "update",
		PollID:      pollID,
		Status:      string(poll.Status),
		HideResults: poll.HideResults,
		CreatorID:   poll.CreatorID.Hex(),
		Counts:      counts,
		TotalVotes:  total,
		ViewersNow:  viewers,
	}
	if pubErr := s.redis.PublishUpdate(ctx, event); pubErr != nil {
		slog.Warn("redis publish failed", "err", pubErr)
	}

	return &CastVoteResult{
		PollID:     pollID,
		Counts:     counts,
		TotalVotes: total,
		ViewersNow: viewers,
	}, nil
}

// VoterFingerprint hashes pollID, IP, and User-Agent so raw IPs are not stored.
func VoterFingerprint(pollID, ip, ua string) string {
	h := sha256.New()
	h.Write([]byte(pollID + "|" + ip + "|" + ua))
	return fmt.Sprintf("%x", h.Sum(nil))
}

func sumCounts(counts map[string]int64) int64 {
	var total int64
	for _, v := range counts {
		total += v
	}
	return total
}

var (
	errRateLimited = &httpError{Code: 429, Msg: "too many votes, please slow down"}
	errPollClosed  = &httpError{Code: 409, Msg: "this poll is closed"}
	errPollExpired = &httpError{Code: 410, Msg: "this poll has expired"}
)

// RebuildRedisFromMongo is called on cold start to sync Redis counts from Mongo.
// It is safe to call concurrently with running servers: counts only go up.
func RebuildRedisFromMongo(ctx context.Context, mongo *repository.MongoRepo, redis *repository.RedisRepo) error {
	slog.Info("rebuilding Redis vote counts from MongoDB...")
	polls, err := mongo.GetAllPolls(ctx)
	if err != nil {
		return fmt.Errorf("cold start: list polls: %w", err)
	}
	for _, p := range polls {
		counts, err := mongo.GetVoteCountsForPoll(ctx, p.ID)
		if err != nil {
			slog.Warn("cold start: get counts", "poll", p.ID.Hex(), "err", err)
			continue
		}
		for _, o := range p.Options {
			if _, exists := counts[o.ID]; !exists {
				counts[o.ID] = 0
			}
		}
		if err = redis.SetCounts(ctx, p.ID.Hex(), counts); err != nil {
			slog.Warn("cold start: set redis counts", "poll", p.ID.Hex(), "err", err)
		}
	}
	slog.Info("Redis rebuild complete", "polls", len(polls))
	return nil
}

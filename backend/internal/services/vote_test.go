package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/livepoll/backend/internal/models"
	"github.com/livepoll/backend/internal/repository"
	"github.com/livepoll/backend/internal/validation"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type mockMongoStore struct {
	poll         *models.Poll
	getErr       error
	createErr    error
	votes        map[string]bool
	updatedState models.PollStatus
	totalVotes   int64
}

func (m *mockMongoStore) GetPoll(_ context.Context, _ primitive.ObjectID) (*models.Poll, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	return m.poll, nil
}

func (m *mockMongoStore) UpdatePollStatus(_ context.Context, _ primitive.ObjectID, status models.PollStatus) error {
	m.updatedState = status
	return nil
}

func (m *mockMongoStore) CreateVote(_ context.Context, v *models.Vote) error {
	if m.createErr != nil {
		return m.createErr
	}
	if m.votes[v.VoterFingerprint] {
		return repository.ErrAlreadyVoted
	}
	m.votes[v.VoterFingerprint] = true
	return nil
}

func (m *mockMongoStore) IncrementPollTotalVotes(_ context.Context, _ primitive.ObjectID, by int64) (int64, error) {
	m.totalVotes += by
	return m.totalVotes, nil
}

func (m *mockMongoStore) GetVoteCountsForPoll(_ context.Context, _ primitive.ObjectID) (map[string]int64, error) {
	return map[string]int64{}, nil
}

type mockRedisStore struct {
	rateAllowed bool
	voters      map[string]bool
	counts      map[string]int64
	viewers     int64
	published   []repository.PollUpdateEvent
}

func newMockRedis() *mockRedisStore {
	return &mockRedisStore{
		rateAllowed: true,
		voters:      make(map[string]bool),
		counts:      make(map[string]int64),
		viewers:     3,
	}
}

func (r *mockRedisStore) CheckVoteRateLimit(_ context.Context, _ string, _ int) (bool, error) {
	return r.rateAllowed, nil
}

func (r *mockRedisStore) SetVoterNX(_ context.Context, pollID, fp string, _ time.Duration) (bool, error) {
	k := pollID + ":" + fp
	if r.voters[k] {
		return false, nil
	}
	r.voters[k] = true
	return true, nil
}

func (r *mockRedisStore) DeleteVoter(_ context.Context, pollID, fp string) error {
	delete(r.voters, pollID+":"+fp)
	return nil
}

func (r *mockRedisStore) IncrCount(_ context.Context, _ string, optionIDs []string) (map[string]int64, error) {
	for _, id := range optionIDs {
		r.counts[id]++
	}
	out := make(map[string]int64, len(r.counts))
	for k, v := range r.counts {
		out[k] = v
	}
	return out, nil
}

func (r *mockRedisStore) GetViewers(_ context.Context, _ string) (int64, error) {
	return r.viewers, nil
}

func (r *mockRedisStore) PublishUpdate(_ context.Context, event repository.PollUpdateEvent) error {
	r.published = append(r.published, event)
	return nil
}

func samplePoll(status models.PollStatus, pollType models.PollType, expiresAt *time.Time) *models.Poll {
	return &models.Poll{
		ID:        primitive.NewObjectID(),
		CreatorID: primitive.NewObjectID(),
		Question:  "Favorite language?",
		Type:      pollType,
		Status:    status,
		ExpiresAt: expiresAt,
		Options: []models.PollOption{
			{ID: "opt1", Text: "Go", Order: 0},
			{ID: "opt2", Text: "JavaScript", Order: 1},
		},
	}
}

func TestCastVote_SuccessAndPublish(t *testing.T) {
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, nil)
	mongo := &mockMongoStore{poll: poll, votes: make(map[string]bool)}
	redis := newMockRedis()
	svc := NewVoteService(mongo, redis, 10)

	res, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if res.Counts["opt1"] != 1 || res.TotalVotes != 1 || res.ViewersNow != 3 {
		t.Fatalf("unexpected vote result: %+v", res)
	}
	if len(redis.published) != 1 || redis.published[0].PollID != poll.ID.Hex() || redis.published[0].EventType != "update" {
		t.Fatalf("expected 1 pubsub update event, got %+v", redis.published)
	}
}

func TestCastVote_RollsBackRedisOnDBFailure(t *testing.T) {
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, nil)
	mongo := &mockMongoStore{poll: poll, votes: make(map[string]bool), createErr: errors.New("transient db timeout")}
	redis := newMockRedis()
	svc := NewVoteService(mongo, redis, 10)

	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"})
	if err == nil {
		t.Fatal("expected error when DB fails")
	}
	if len(redis.voters) != 0 {
		t.Fatalf("expected redis voter lock to roll back on transient error, got %v", redis.voters)
	}
}

func TestCastVote_DuplicateRejectedByRedis(t *testing.T) {
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, nil)
	mongo := &mockMongoStore{poll: poll, votes: make(map[string]bool)}
	redis := newMockRedis()
	svc := NewVoteService(mongo, redis, 10)

	if _, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"}); err != nil {
		t.Fatalf("first vote failed: %v", err)
	}
	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt2"})
	if !errors.Is(err, repository.ErrAlreadyVoted) {
		t.Fatalf("expected ErrAlreadyVoted, got %v", err)
	}
}

func TestCastVote_ClosedPoll(t *testing.T) {
	poll := samplePoll(models.PollStatusClosed, models.PollTypeSingle, nil)
	svc := NewVoteService(&mockMongoStore{poll: poll, votes: make(map[string]bool)}, newMockRedis(), 10)

	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"})
	if !errors.Is(err, errPollClosed) {
		t.Fatalf("expected errPollClosed, got %v", err)
	}
}

func TestCastVote_ExpiredPoll(t *testing.T) {
	past := time.Now().Add(-10 * time.Minute)
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, &past)
	mongo := &mockMongoStore{poll: poll, votes: make(map[string]bool)}
	svc := NewVoteService(mongo, newMockRedis(), 10)

	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"})
	if !errors.Is(err, errPollExpired) {
		t.Fatalf("expected errPollExpired, got %v", err)
	}
	if mongo.updatedState != models.PollStatusExpired {
		t.Errorf("expected poll status to update to expired, got %q", mongo.updatedState)
	}
}

func TestCastVote_RateLimited(t *testing.T) {
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, nil)
	redis := newMockRedis()
	redis.rateAllowed = false
	svc := NewVoteService(&mockMongoStore{poll: poll, votes: make(map[string]bool)}, redis, 10)

	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"opt1"})
	if !errors.Is(err, errRateLimited) {
		t.Fatalf("expected errRateLimited, got %v", err)
	}
}

func TestCastVote_InvalidOption(t *testing.T) {
	poll := samplePoll(models.PollStatusActive, models.PollTypeSingle, nil)
	svc := NewVoteService(&mockMongoStore{poll: poll, votes: make(map[string]bool)}, newMockRedis(), 10)

	_, err := svc.CastVote(context.Background(), poll.ID.Hex(), "1.2.3.4", "Mozilla", []string{"bad_opt"})
	var ve *validation.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *validation.ValidationError, got %T (%v)", err, err)
	}
}

func TestVoterFingerprint_Deterministic(t *testing.T) {
	fp1 := VoterFingerprint("poll123", "192.168.1.1", "Mozilla/5.0")
	fp2 := VoterFingerprint("poll123", "192.168.1.1", "Mozilla/5.0")
	if fp1 != fp2 {
		t.Errorf("fingerprint not deterministic: %s != %s", fp1, fp2)
	}
}

func TestVoterFingerprint_DifferentIPs(t *testing.T) {
	fp1 := VoterFingerprint("poll123", "1.2.3.4", "ua")
	fp2 := VoterFingerprint("poll123", "5.6.7.8", "ua")
	if fp1 == fp2 {
		t.Error("different IPs should produce different fingerprints")
	}
}

func TestSumCounts(t *testing.T) {
	cases := []struct {
		counts map[string]int64
		want   int64
	}{
		{map[string]int64{"a": 5, "b": 3, "c": 2}, 10},
		{map[string]int64{}, 0},
		{map[string]int64{"x": 100}, 100},
	}
	for _, tc := range cases {
		got := sumCounts(tc.counts)
		if got != tc.want {
			t.Errorf("sumCounts(%v) = %d, want %d", tc.counts, got, tc.want)
		}
	}
}

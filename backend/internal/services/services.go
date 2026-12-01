package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/livepoll/backend/internal/models"
	"github.com/livepoll/backend/internal/repository"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

// AuthService handles user registration and authentication.
type AuthService struct {
	mongo *repository.MongoRepo
}

// NewAuthService creates an AuthService.
func NewAuthService(mongo *repository.MongoRepo) *AuthService {
	return &AuthService{mongo: mongo}
}

// SignupRequest is the validated signup payload.
type SignupRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// SignupError is a map of field -> error message.
type SignupError map[string]string

func (e SignupError) Error() string {
	var parts []string
	for f, m := range e {
		parts = append(parts, f+": "+m)
	}
	return strings.Join(parts, "; ")
}

// Signup validates input, hashes the password, and creates the user.
func (s *AuthService) Signup(ctx context.Context, req SignupRequest) (*models.User, error) {
	errs := make(SignupError)

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Username = strings.TrimSpace(req.Username)

	if !isValidEmail(req.Email) {
		errs["email"] = "invalid email address"
	}
	if utf8.RuneCountInString(req.Username) < 3 || utf8.RuneCountInString(req.Username) > 32 {
		errs["username"] = "username must be between 3 and 32 characters"
	}
	if len(req.Password) < 8 {
		errs["password"] = "password must be at least 8 characters"
	}
	if len(errs) > 0 {
		return nil, errs
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		Email:        req.Email,
		Username:     req.Username,
		PasswordHash: string(hash),
	}
	if err = s.mongo.CreateUser(ctx, user); err != nil {
		if err == repository.ErrDuplicateEmail {
			return nil, SignupError{"email": "email already registered"}
		}
		if err == repository.ErrDuplicateUsername {
			return nil, SignupError{"username": "username already taken"}
		}
		return nil, err
	}
	return user, nil
}

// Login verifies credentials and returns the user on success.
func (s *AuthService) Login(ctx context.Context, email, password string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.mongo.GetUserByEmail(ctx, email)
	if err != nil {
		// Don't leak whether the email exists
		return nil, fmt.Errorf("%w", errInvalidCredentials)
	}
	if err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errInvalidCredentials
	}
	return user, nil
}

var errInvalidCredentials = &httpError{Code: http.StatusUnauthorized, Msg: "invalid email or password"}

// httpError is a typed error that carries an HTTP status code.
type httpError struct {
	Code int
	Msg  string
}

func (e *httpError) Error() string { return e.Msg }

// StatusCode returns the HTTP status code associated with this error.
func (e *httpError) StatusCode() int { return e.Code }

// IsHTTPError returns the http error and true if err is an *httpError.
func IsHTTPError(err error) (*httpError, bool) {
	var he *httpError
	if e, ok := err.(*httpError); ok {
		he = e
		return he, true
	}
	return nil, false
}

// GetUserByID looks up a user by their ObjectID string.
func (s *AuthService) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, repository.ErrNotFound
	}
	return s.mongo.GetUserByID(ctx, oid)
}

func isValidEmail(email string) bool {
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	domainParts := strings.Split(parts[1], ".")
	return len(domainParts) >= 2 && domainParts[len(domainParts)-1] != ""
}

// ---- Poll service ----

// PollService handles poll business logic.
type PollService struct {
	mongo *repository.MongoRepo
	redis *repository.RedisRepo
}

// NewPollService creates a PollService.
func NewPollService(mongo *repository.MongoRepo, redis *repository.RedisRepo) *PollService {
	return &PollService{mongo: mongo, redis: redis}
}

// CreatePollInput is the processed, validated input from the handler.
type CreatePollInput struct {
	Question    string
	Options     []string
	Type        models.PollType
	HideResults bool
	ExpiresAt   *time.Time
}

// CreatePoll creates a poll in MongoDB and initialises the Redis hash.
func (s *PollService) CreatePoll(ctx context.Context, creatorID string, in CreatePollInput) (*models.PollWithCounts, error) {
	cid, err := primitive.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, repository.ErrNotFound
	}

	// Build PollOption slice with stable IDs
	opts := make([]models.PollOption, len(in.Options))
	for i, text := range in.Options {
		opts[i] = models.PollOption{
			ID:    primitive.NewObjectID().Hex(),
			Text:  text,
			Order: i,
		}
	}

	poll := &models.Poll{
		CreatorID:   cid,
		Question:    in.Question,
		Options:     opts,
		Type:        in.Type,
		Status:      models.PollStatusActive,
		HideResults: in.HideResults,
		ExpiresAt:   in.ExpiresAt,
		TotalVotes:  0,
	}
	if err = s.mongo.CreatePoll(ctx, poll); err != nil {
		return nil, err
	}

	// Pre-seed Redis hash with zero counts for each option
	initCounts := make(map[string]int64, len(opts))
	for _, o := range opts {
		initCounts[o.ID] = 0
	}
	_ = s.redis.SetCounts(ctx, poll.ID.Hex(), initCounts)

	return &models.PollWithCounts{Poll: *poll, Counts: initCounts}, nil
}

// GetPoll fetches a poll with live counts from Redis (falls back to Mongo).
func (s *PollService) GetPoll(ctx context.Context, pollID string) (*models.PollWithCounts, error) {
	return s.GetPollForViewer(ctx, pollID, "", "", "")
}

// GetPollForViewer fetches a poll for a specific viewer, enforcing hide_results
// on the server when the poll is active and the viewer is neither the owner nor a voter.
func (s *PollService) GetPollForViewer(ctx context.Context, pollID, callerID, ip, userAgent string) (*models.PollWithCounts, error) {
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, repository.ErrNotFound
	}
	poll, err := s.mongo.GetPoll(ctx, oid)
	if err != nil {
		return nil, err
	}

	// Mark expired polls on read
	if poll.ExpiresAt != nil && poll.ExpiresAt.Before(time.Now()) && poll.Status == models.PollStatusActive {
		poll.Status = models.PollStatusExpired
		_ = s.mongo.UpdatePollStatus(ctx, oid, models.PollStatusExpired)
	}

	hasVoted := false
	if ip != "" {
		fp := VoterFingerprint(pollID, ip, userAgent)
		if ok, rErr := s.redis.HasVoter(ctx, pollID, fp); rErr == nil && ok {
			hasVoted = true
		} else if ok, mErr := s.mongo.HasVoterVoted(ctx, oid, fp); mErr == nil && ok {
			hasVoted = true
		}
	}

	isOwner := callerID != "" && poll.CreatorID.Hex() == callerID
	viewers, _ := s.redis.GetViewers(ctx, pollID)

	if poll.HideResults && poll.Status == models.PollStatusActive && !isOwner && !hasVoted {
		poll.TotalVotes = 0
		return &models.PollWithCounts{
			Poll:          *poll,
			Counts:        map[string]int64{},
			ViewersNow:    viewers,
			HasVoted:      false,
			ResultsHidden: true,
		}, nil
	}

	counts, err := s.redis.GetCounts(ctx, pollID)
	if err != nil || len(counts) == 0 {
		// Cold path: rebuild from Mongo and pre-seed zero counts for options
		counts, err = s.mongo.GetVoteCountsForPoll(ctx, oid)
		if err != nil {
			counts = make(map[string]int64)
		}
		for _, o := range poll.Options {
			if _, exists := counts[o.ID]; !exists {
				counts[o.ID] = 0
			}
		}
		if len(counts) > 0 {
			_ = s.redis.SetCounts(ctx, pollID, counts)
		}
	}

	return &models.PollWithCounts{
		Poll:       *poll,
		Counts:     counts,
		ViewersNow: viewers,
		HasVoted:   hasVoted,
	}, nil
}

// GetMyPolls returns all polls created by the given user with live counts.
func (s *PollService) GetMyPolls(ctx context.Context, creatorID string) ([]*models.PollWithCounts, error) {
	cid, err := primitive.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, repository.ErrNotFound
	}
	polls, err := s.mongo.GetPollsByCreator(ctx, cid)
	if err != nil {
		return nil, err
	}
	result := make([]*models.PollWithCounts, 0, len(polls))
	for _, p := range polls {
		if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) && p.Status == models.PollStatusActive {
			p.Status = models.PollStatusExpired
			_ = s.mongo.UpdatePollStatus(ctx, p.ID, models.PollStatusExpired)
		}
		counts, _ := s.redis.GetCounts(ctx, p.ID.Hex())
		if len(counts) == 0 {
			counts, _ = s.mongo.GetVoteCountsForPoll(ctx, p.ID)
		}
		viewers, _ := s.redis.GetViewers(ctx, p.ID.Hex())
		result = append(result, &models.PollWithCounts{Poll: *p, Counts: counts, ViewersNow: viewers})
	}
	return result, nil
}

// ClosePoll changes a poll's status to closed and broadcasts the status change
// over Redis Pub/Sub so live watchers see it without refreshing.
func (s *PollService) ClosePoll(ctx context.Context, pollID, callerID string) error {
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return repository.ErrNotFound
	}
	poll, err := s.mongo.GetPoll(ctx, oid)
	if err != nil {
		return err
	}
	if poll.CreatorID.Hex() != callerID {
		return errForbidden
	}
	if poll.Status == models.PollStatusExpired {
		return errPollExpired
	}
	if poll.Status == models.PollStatusClosed {
		return nil
	}
	if err := s.mongo.UpdatePollStatus(ctx, oid, models.PollStatusClosed); err != nil {
		return err
	}

	counts, _ := s.redis.GetCounts(ctx, pollID)
	if len(counts) == 0 {
		counts, _ = s.mongo.GetVoteCountsForPoll(ctx, oid)
	}
	viewers, _ := s.redis.GetViewers(ctx, pollID)

	_ = s.redis.PublishUpdate(ctx, repository.PollUpdateEvent{
		EventType:  "status",
		PollID:     pollID,
		Status:     string(models.PollStatusClosed),
		CreatorID:  poll.CreatorID.Hex(),
		Counts:     counts,
		TotalVotes: poll.TotalVotes,
		ViewersNow: viewers,
	})
	return nil
}

// DeletePoll removes a poll, its votes in MongoDB, its Redis keys, and notifies live watchers.
func (s *PollService) DeletePoll(ctx context.Context, pollID, callerID string) error {
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return repository.ErrNotFound
	}
	poll, err := s.mongo.GetPoll(ctx, oid)
	if err != nil {
		return err
	}
	if poll.CreatorID.Hex() != callerID {
		return errForbidden
	}
	if err := s.mongo.DeletePoll(ctx, oid); err != nil {
		return err
	}
	_ = s.redis.PublishUpdate(ctx, repository.PollUpdateEvent{
		EventType: "deleted",
		PollID:    pollID,
	})
	_ = s.redis.DeletePollKeys(ctx, pollID)
	return nil
}

var errForbidden = &httpError{Code: http.StatusForbidden, Msg: "you are not the owner of this poll"}

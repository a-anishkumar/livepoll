package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// User represents an authenticated user of the platform.
type User struct {
	ID           primitive.ObjectID `bson:"_id,omitempty"      json:"id"`
	Email        string             `bson:"email"              json:"email"`
	Username     string             `bson:"username"           json:"username"`
	PasswordHash string             `bson:"password_hash"      json:"-"`
	CreatedAt    time.Time          `bson:"created_at"         json:"created_at"`
	UpdatedAt    time.Time          `bson:"updated_at"         json:"updated_at"`
}

// PollOption is a single choice within a poll.
type PollOption struct {
	ID    string `bson:"id"    json:"id"`
	Text  string `bson:"text"  json:"text"`
	Order int    `bson:"order" json:"order"`
}

// PollType determines whether voters can select one or many options.
type PollType string

const (
	PollTypeSingle   PollType = "single"
	PollTypeMultiple PollType = "multiple"
)

// PollStatus tracks the lifecycle of a poll.
type PollStatus string

const (
	PollStatusActive  PollStatus = "active"
	PollStatusClosed  PollStatus = "closed"
	PollStatusExpired PollStatus = "expired"
)

// Poll is the core domain entity.
type Poll struct {
	ID            primitive.ObjectID `bson:"_id,omitempty"       json:"id"`
	CreatorID     primitive.ObjectID `bson:"creator_id"          json:"creator_id"`
	Question      string             `bson:"question"            json:"question"`
	Options       []PollOption       `bson:"options"             json:"options"`
	Type          PollType           `bson:"type"                json:"type"`
	Status        PollStatus         `bson:"status"              json:"status"`
	HideResults   bool               `bson:"hide_results"        json:"hide_results"`
	ExpiresAt     *time.Time         `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	TotalVotes    int64              `bson:"total_votes"         json:"total_votes"`
	CreatedAt     time.Time          `bson:"created_at"          json:"created_at"`
	UpdatedAt     time.Time          `bson:"updated_at"          json:"updated_at"`
}

// Vote records a single casting of votes for a poll.
type Vote struct {
	ID             primitive.ObjectID `bson:"_id,omitempty"  json:"id"`
	PollID         primitive.ObjectID `bson:"poll_id"        json:"poll_id"`
	VoterFingerprint string           `bson:"voter_fp"       json:"voter_fp"` // IP + UA hash
	OptionIDs      []string           `bson:"option_ids"     json:"option_ids"`
	CreatedAt      time.Time          `bson:"created_at"     json:"created_at"`
}

// PollWithCounts is a Poll enriched with live vote counts read from Redis.
type PollWithCounts struct {
	Poll
	Counts        map[string]int64 `json:"counts"` // option_id -> count
	ViewersNow    int64            `json:"viewers_now"`
	HasVoted      bool             `json:"has_voted"`
	ResultsHidden bool             `json:"results_hidden,omitempty"`
}

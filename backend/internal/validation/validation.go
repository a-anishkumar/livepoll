package validation

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxQuestionLength = 300
	MinOptions        = 2
	MaxOptions        = 10
	MaxOptionLength   = 150
)

// CreatePollRequest is the validated input for creating a poll.
type CreatePollRequest struct {
	Question    string     `json:"question"`
	Options     []string   `json:"options"`
	Type        string     `json:"type"`        // "single" | "multiple"
	HideResults bool       `json:"hide_results"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// CastVoteRequest is the validated input for casting a vote.
type CastVoteRequest struct {
	OptionIDs []string `json:"option_ids"`
}

// ValidationError is returned when user input fails validation.
type ValidationError struct {
	Fields map[string]string `json:"fields"`
}

func (e *ValidationError) Error() string {
	var parts []string
	for f, msg := range e.Fields {
		parts = append(parts, fmt.Sprintf("%s: %s", f, msg))
	}
	return strings.Join(parts, "; ")
}

// ValidateCreatePoll validates all fields of a CreatePollRequest.
// It returns a *ValidationError if any field is invalid, or a plain error
// for unexpected issues.
func ValidateCreatePoll(req *CreatePollRequest) error {
	errs := make(map[string]string)

	// --- Question ---
	q := strings.TrimSpace(req.Question)
	if q == "" {
		errs["question"] = "question is required"
	} else if utf8.RuneCountInString(q) > MaxQuestionLength {
		errs["question"] = fmt.Sprintf("question must be at most %d characters", MaxQuestionLength)
	}
	req.Question = q

	// --- Options ---
	if len(req.Options) < MinOptions {
		errs["options"] = fmt.Sprintf("at least %d options are required", MinOptions)
	} else if len(req.Options) > MaxOptions {
		errs["options"] = fmt.Sprintf("at most %d options are allowed", MaxOptions)
	} else {
		seen := make(map[string]bool)
		for i, opt := range req.Options {
			opt = strings.TrimSpace(opt)
			if opt == "" {
				errs[fmt.Sprintf("options[%d]", i)] = "option text must not be empty"
				continue
			}
			if utf8.RuneCountInString(opt) > MaxOptionLength {
				errs[fmt.Sprintf("options[%d]", i)] = fmt.Sprintf("option must be at most %d characters", MaxOptionLength)
				continue
			}
			lower := strings.ToLower(opt)
			if seen[lower] {
				errs[fmt.Sprintf("options[%d]", i)] = "duplicate option text"
				continue
			}
			seen[lower] = true
			req.Options[i] = opt
		}
	}

	// --- Type ---
	if req.Type == "" {
		req.Type = "single"
	}
	if req.Type != "single" && req.Type != "multiple" {
		errs["type"] = `type must be "single" or "multiple"`
	}

	// --- Expiry ---
	if req.ExpiresAt != nil && req.ExpiresAt.Before(time.Now().Add(time.Minute)) {
		errs["expires_at"] = "expiry must be at least 1 minute in the future"
	}

	if len(errs) > 0 {
		return &ValidationError{Fields: errs}
	}
	return nil
}

// ValidateCastVote validates a vote submission against a poll's options.
func ValidateCastVote(req *CastVoteRequest, pollType string, optionIDs []string) error {
	errs := make(map[string]string)

	if len(req.OptionIDs) == 0 {
		errs["option_ids"] = "at least one option must be selected"
		return &ValidationError{Fields: errs}
	}

	if pollType == "single" && len(req.OptionIDs) > 1 {
		errs["option_ids"] = "single-choice poll only allows one selection"
	}

	// Build valid set
	valid := make(map[string]bool, len(optionIDs))
	for _, id := range optionIDs {
		valid[id] = true
	}

	seenSelected := make(map[string]bool)
	for _, id := range req.OptionIDs {
		if !valid[id] {
			errs["option_ids"] = fmt.Sprintf("option %q is not valid for this poll", id)
			break
		}
		if seenSelected[id] {
			errs["option_ids"] = "duplicate option in selection"
			break
		}
		seenSelected[id] = true
	}

	if len(errs) > 0 {
		return &ValidationError{Fields: errs}
	}
	return nil
}

// IsValidObjectID returns true if s is a valid 24-hex MongoDB ObjectID.
func IsValidObjectID(s string) bool {
	if len(s) != 24 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ErrNotValidationError is returned when a non-validation error occurs.
var ErrNotValidationError = errors.New("not a validation error")

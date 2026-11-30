package validation

import (
	"testing"
	"time"
)

func TestValidateCreatePoll_Valid(t *testing.T) {
	req := &CreatePollRequest{
		Question: "What is your favourite color?",
		Options:  []string{"Red", "Green", "Blue"},
		Type:     "single",
	}
	if err := ValidateCreatePoll(req); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestValidateCreatePoll_EmptyQuestion(t *testing.T) {
	req := &CreatePollRequest{
		Question: "   ",
		Options:  []string{"A", "B"},
	}
	err := ValidateCreatePoll(req)
	if err == nil {
		t.Fatal("expected error for empty question")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	if _, exists := ve.Fields["question"]; !exists {
		t.Error("expected 'question' field in validation errors")
	}
}

func TestValidateCreatePoll_TooFewOptions(t *testing.T) {
	req := &CreatePollRequest{
		Question: "Test?",
		Options:  []string{"Only one"},
	}
	err := ValidateCreatePoll(req)
	if err == nil {
		t.Fatal("expected error for too few options")
	}
}

func TestValidateCreatePoll_TooManyOptions(t *testing.T) {
	opts := make([]string, 11)
	for i := range opts {
		opts[i] = "Option"
	}
	req := &CreatePollRequest{Question: "Test?", Options: opts}
	err := ValidateCreatePoll(req)
	if err == nil {
		t.Fatal("expected error for too many options")
	}
}

func TestValidateCreatePoll_DuplicateOptions(t *testing.T) {
	req := &CreatePollRequest{
		Question: "Test?",
		Options:  []string{"Apple", "apple", "Banana"},
	}
	err := ValidateCreatePoll(req)
	if err == nil {
		t.Fatal("expected error for duplicate options")
	}
}

func TestValidateCreatePoll_PastExpiry(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	req := &CreatePollRequest{
		Question:  "Test?",
		Options:   []string{"A", "B"},
		ExpiresAt: &past,
	}
	err := ValidateCreatePoll(req)
	if err == nil {
		t.Fatal("expected error for past expiry")
	}
}

func TestValidateCastVote_SingleChoice(t *testing.T) {
	req := &CastVoteRequest{OptionIDs: []string{"opt1"}}
	err := ValidateCastVote(req, "single", []string{"opt1", "opt2"})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestValidateCastVote_SingleChoiceTooMany(t *testing.T) {
	req := &CastVoteRequest{OptionIDs: []string{"opt1", "opt2"}}
	err := ValidateCastVote(req, "single", []string{"opt1", "opt2"})
	if err == nil {
		t.Fatal("expected error for multiple selections in single-choice poll")
	}
}

func TestValidateCastVote_InvalidOption(t *testing.T) {
	req := &CastVoteRequest{OptionIDs: []string{"opt99"}}
	err := ValidateCastVote(req, "single", []string{"opt1", "opt2"})
	if err == nil {
		t.Fatal("expected error for invalid option id")
	}
}

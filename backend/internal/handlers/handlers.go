package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/livepoll/backend/internal/config"
	"github.com/livepoll/backend/internal/middleware"
	"github.com/livepoll/backend/internal/models"
	"github.com/livepoll/backend/internal/repository"
	"github.com/livepoll/backend/internal/services"
	"github.com/livepoll/backend/internal/validation"
)

// AuthHandler handles signup and login requests.
type AuthHandler struct {
	auth *services.AuthService
	cfg  *config.Config
}

// NewAuthHandler creates an AuthHandler.
func NewAuthHandler(auth *services.AuthService, cfg *config.Config) *AuthHandler {
	return &AuthHandler{auth: auth, cfg: cfg}
}

// Signup handles POST /auth/signup
func (h *AuthHandler) Signup(c *gin.Context) {
	var req services.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	user, err := h.auth.Signup(c.Request.Context(), req)
	if err != nil {
		if se, ok := err.(services.SignupError); ok {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": map[string]string(se)})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create account"})
		return
	}

	token, err := middleware.GenerateJWT(user.ID.Hex(), user.Username, h.cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not generate token"})
		return
	}

	setTokenCookie(c, token, h.cfg)
	c.JSON(http.StatusCreated, gin.H{
		"token": token,
		"user":  user,
	})
}

// Login handles POST /auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	user, err := h.auth.Login(c.Request.Context(), body.Email, body.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := middleware.GenerateJWT(user.ID.Hex(), user.Username, h.cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not generate token"})
		return
	}

	setTokenCookie(c, token, h.cfg)
	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user":  user,
	})
}

// Logout clears the auth cookie.
func (h *AuthHandler) Logout(c *gin.Context) {
	if h.cfg.IsProduction() {
		c.SetSameSite(http.SameSiteNoneMode)
	} else {
		c.SetSameSite(http.SameSiteLaxMode)
	}
	c.SetCookie("livepoll_token", "", -1, "/", "", h.cfg.IsProduction(), true)
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

// Me returns the currently authenticated user.
func (h *AuthHandler) Me(c *gin.Context) {
	userID, _ := c.Get("userID")
	user, err := h.auth.GetUserByID(c.Request.Context(), userID.(string))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func setTokenCookie(c *gin.Context, token string, cfg *config.Config) {
	maxAge := cfg.JWTExpiryHours * 3600
	if cfg.IsProduction() {
		c.SetSameSite(http.SameSiteNoneMode)
	} else {
		c.SetSameSite(http.SameSiteLaxMode)
	}
	c.SetCookie("livepoll_token", token, maxAge, "/", "", cfg.IsProduction(), true)
}

// ---- Poll handler ----

// PollHandler handles poll CRUD endpoints.
type PollHandler struct {
	polls *services.PollService
	votes *services.VoteService
}

// NewPollHandler creates a PollHandler.
func NewPollHandler(polls *services.PollService, votes *services.VoteService) *PollHandler {
	return &PollHandler{polls: polls, votes: votes}
}

// CreatePoll handles POST /polls
func (h *PollHandler) CreatePoll(c *gin.Context) {
	var req validation.CreatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if err := validation.ValidateCreatePoll(&req); err != nil {
		if ve, ok := err.(*validation.ValidationError); ok {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": ve.Fields})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, _ := c.Get("userID")

	pollType := models.PollTypeSingle
	if req.Type == "multiple" {
		pollType = models.PollTypeMultiple
	}

	poll, err := h.polls.CreatePoll(c.Request.Context(), userID.(string), services.CreatePollInput{
		Question:    req.Question,
		Options:     req.Options,
		Type:        pollType,
		HideResults: req.HideResults,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create poll"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"poll": poll})
}

// GetPoll handles GET /polls/:id
func (h *PollHandler) GetPoll(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}

	callerID := ""
	if v, ok := c.Get("userID"); ok {
		if s, ok := v.(string); ok {
			callerID = s
		}
	}

	poll, err := h.polls.GetPollForViewer(c.Request.Context(), pollID, callerID, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load poll"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

// GetMyPolls handles GET /polls/my
func (h *PollHandler) GetMyPolls(c *gin.Context) {
	userID, _ := c.Get("userID")
	polls, err := h.polls.GetMyPolls(c.Request.Context(), userID.(string))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load polls"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"polls": polls})
}

// ClosePoll handles PATCH /polls/:id/close
func (h *PollHandler) ClosePoll(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}
	userID, _ := c.Get("userID")
	if err := h.polls.ClosePoll(c.Request.Context(), pollID, userID.(string)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "poll closed"})
}

// DeletePoll handles DELETE /polls/:id
func (h *PollHandler) DeletePoll(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}
	userID, _ := c.Get("userID")
	if err := h.polls.DeletePoll(c.Request.Context(), pollID, userID.(string)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "poll deleted"})
}

// CastVote handles POST /polls/:id/vote
func (h *PollHandler) CastVote(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}

	var req validation.CastVoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ip := c.ClientIP()
	ua := c.GetHeader("User-Agent")

	result, err := h.votes.CastVote(c.Request.Context(), pollID, ip, ua, req.OptionIDs)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"result": result})
}

// ExportCSV handles GET /polls/:id/export
func (h *PollHandler) ExportCSV(c *gin.Context) {
	pollID := c.Param("id")
	if !validation.IsValidObjectID(pollID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}

	callerID := ""
	if v, ok := c.Get("userID"); ok {
		if s, ok := v.(string); ok {
			callerID = s
		}
	}

	poll, err := h.polls.GetPollForViewer(c.Request.Context(), pollID, callerID, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load poll"})
		return
	}

	if poll.ResultsHidden {
		c.JSON(http.StatusForbidden, gin.H{"error": "results are hidden until you vote"})
		return
	}

	total := poll.TotalVotes
	if total == 0 {
		for _, count := range poll.Counts {
			total += count
		}
	}

	var sb strings.Builder
	sb.WriteString("Option,Votes,Percentage\n")
	for _, opt := range poll.Options {
		count := poll.Counts[opt.ID]
		pct := 0.0
		if total > 0 {
			pct = float64(count) / float64(total) * 100
		}
		sb.WriteString(csvEscape(opt.Text))
		sb.WriteString(",")
		sb.WriteString(fmt.Sprintf("%d,%.2f%%\n", count, pct))
	}

	c.Header("Content-Disposition", "attachment; filename=poll-results.csv")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(sb.String()))
}

// respondError maps domain errors to HTTP status codes.
func respondError(c *gin.Context, err error) {
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrAlreadyVoted) {
		c.JSON(http.StatusConflict, gin.H{"error": "you have already voted on this poll"})
		return
	}
	var ve *validation.ValidationError
	if errors.As(err, &ve) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": ve.Fields})
		return
	}
	var coder interface{ StatusCode() int }
	if errors.As(err, &coder) {
		c.JSON(coder.StatusCode(), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

func csvEscape(s string) string {
	// Guard against CSV formula injection in spreadsheet tools
	if len(s) > 0 && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		s = "'" + s
	}
	if strings.ContainsAny(s, "\",\r\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

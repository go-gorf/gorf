package admin

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

type loginInput struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// login serves the sign-in page's form. Every failure is answered alike,
// so that the page does not tell which usernames exist, and a client that
// keeps failing is made to wait.
func (s *Site) login(c *gin.Context) {
	client := c.ClientIP()
	if !s.attempts.allowed(client) {
		gorf.Fail(c, gorf.NewError(http.StatusTooManyRequests, "too many attempts; wait a minute and try again"))
		return
	}
	var in loginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		gorf.Fail(c, gorf.BadRequest("a username and a password are required"))
		return
	}
	token, err := s.options.Login(c.Request.Context(), in.Username, in.Password)
	var refused *gorf.Error
	switch {
	case err == nil && token != "":
		c.JSON(http.StatusOK, gin.H{"token": token})
	case err == nil, errors.Is(err, gorf.ErrNotFound), errors.As(err, &refused):
		s.attempts.failed(client)
		gorf.Fail(c, gorf.Unauthorized("wrong username or password"))
	default:
		gorf.Fail(c, err)
	}
}

// attempts counts each client's failed sign-ins over the last minute.
type attempts struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	now      func() time.Time
}

const (
	attemptsAllowed = 5
	attemptsWindow  = time.Minute
)

func newAttempts() *attempts {
	return &attempts{failures: map[string][]time.Time{}, now: time.Now}
}

// recent drops the client's failures that are older than the window.
func (a *attempts) recent(client string) []time.Time {
	cutoff := a.now().Add(-attemptsWindow)
	kept := a.failures[client][:0]
	for _, at := range a.failures[client] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(a.failures, client)
		return nil
	}
	a.failures[client] = kept
	return kept
}

func (a *attempts) allowed(client string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.recent(client)) < attemptsAllowed
}

func (a *attempts) failed(client string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failures[client] = append(a.recent(client), a.now())
}

package handler

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/middleware"
	"github.com/this2api/this2api/internal/schema"
	"github.com/this2api/this2api/internal/store"
)

const (
	maxLoginAttempts     = 5
	lockoutDuration      = 5 * time.Minute
	rateLimitCleanupFreq = 10 * time.Minute
)

type loginAttempt struct {
	Count    int
	LockedAt time.Time
}

var (
	loginAttempts   = make(map[string]*loginAttempt)
	loginAttemptsMu sync.Mutex
)

func init() {
	// Periodic cleanup of stale rate-limit entries
	go func() {
		ticker := time.NewTicker(rateLimitCleanupFreq)
		defer ticker.Stop()
		for range ticker.C {
			cleanupStaleAttempts()
		}
	}()
}

func cleanupStaleAttempts() {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	now := time.Now()
	for ip, attempt := range loginAttempts {
		// Remove entries where lockout expired or count is low and stale (>10min old)
		if attempt.Count >= maxLoginAttempts {
			if now.After(attempt.LockedAt.Add(lockoutDuration)) {
				delete(loginAttempts, ip)
			}
		} else if now.After(attempt.LockedAt.Add(rateLimitCleanupFreq)) {
			delete(loginAttempts, ip)
		}
	}
}

func checkRateLimit(ip string) (allowed bool, retryAfter int) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()

	attempt, ok := loginAttempts[ip]
	if !ok {
		return true, 0
	}
	if attempt.Count >= maxLoginAttempts {
		remaining := time.Until(attempt.LockedAt.Add(lockoutDuration))
		if remaining > 0 {
			return false, int(remaining.Seconds()) + 1
		}
		// Lockout expired, reset
		delete(loginAttempts, ip)
		return true, 0
	}
	return true, 0
}

func recordFailedLogin(ip string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()

	attempt, ok := loginAttempts[ip]
	if !ok {
		attempt = &loginAttempt{}
		loginAttempts[ip] = attempt
	}
	attempt.Count++
	attempt.LockedAt = time.Now()
}

func clearLoginAttempts(ip string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	delete(loginAttempts, ip)
}

func AdminLogin(c *gin.Context) {
	ip := c.ClientIP()

	allowed, retryAfter := checkRateLimit(ip)
	if !allowed {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error":       "too many login attempts, please try again later",
			"retry_after": retryAfter,
		})
		return
	}

	var req schema.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	admin, err := store.GetAdminByUsername(req.Username)
	if err != nil {
		recordFailedLogin(ip)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !store.VerifyAdminPassword(admin, req.Password) {
		recordFailedLogin(ip)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	token, expiresAt, err := middleware.GenerateJWT(admin.ID, admin.Username, req.RememberMe)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	clearLoginAttempts(ip)
	c.JSON(http.StatusOK, schema.LoginResponse{Token: token, ExpiresAt: expiresAt})
}

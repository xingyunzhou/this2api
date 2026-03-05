package pool

import (
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/store"
)

// AccountEntry is an in-memory representation of an account for the pool.
type AccountEntry struct {
	ID           uint
	Email        string
	Password     string
	IDToken      string
	AccessToken  string
	RefreshToken string
	Status       string // active | disabled | error
	FailCount    int
	CooldownUntil time.Time
	QuotaRemaining float64
}

// Pool manages a pool of accounts with round-robin scheduling.
type Pool struct {
	mu              sync.RWMutex
	accounts        []*AccountEntry
	index           atomic.Uint64
	refreshing      sync.Map // map[uint]bool — prevents duplicate refreshes for same account
	quotaChecking   sync.Map // map[uint]bool — prevents duplicate async quota checks in MarkFail
	successQuotaChk sync.Map // map[uint]bool — prevents duplicate async quota checks in MarkSuccess
	lastQuotaCheck  sync.Map // map[uint]time.Time — per-account throttle for post-request quota refresh
}

// Global pool instance
var Global = &Pool{}

// Reload loads active accounts from the database into memory.
// First recovers any error accounts whose cooldown has expired.
func (p *Pool) Reload() {
	// Auto-recover error accounts with expired cooldown
	recovered, err := store.RecoverExpiredCooldowns()
	if err != nil {
		slog.Warn("failed to recover expired cooldowns", "error", err)
	} else if recovered > 0 {
		slog.Info("auto-recovered accounts from cooldown", "count", recovered)
	}

	accounts, err := store.GetActiveAccounts()
	if err != nil {
		slog.Error("failed to load accounts", "error", err)
		return
	}

	entries := make([]*AccountEntry, 0, len(accounts))
	for _, acc := range accounts {
		entries = append(entries, &AccountEntry{
			ID:             acc.ID,
			Email:          acc.Email,
			Password:       acc.Password,
			IDToken:        acc.IDToken,
			AccessToken:    acc.AccessToken,
			RefreshToken:   acc.RefreshToken,
			Status:         acc.Status,
			QuotaRemaining: acc.QuotaRemaining,
		})
	}

	p.mu.Lock()
	p.accounts = entries
	p.mu.Unlock()

	// Clean up stale throttle entries for accounts no longer in pool
	activeIDs := make(map[uint]bool, len(entries))
	for _, e := range entries {
		activeIDs[e.ID] = true
	}
	p.lastQuotaCheck.Range(func(key, _ any) bool {
		if id, ok := key.(uint); ok && !activeIDs[id] {
			p.lastQuotaCheck.Delete(key)
		}
		return true
	})

	slog.Info("account pool loaded", "count", len(entries))
}

// Size returns total accounts in pool.
func (p *Pool) Size() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.accounts)
}

// Available returns number of usable accounts (not disabled, not in cooldown).
func (p *Pool) Available() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	now := time.Now()
	count := 0
	for _, acc := range p.accounts {
		if acc.Status == "active" && now.After(acc.CooldownUntil) {
			count++
		}
	}
	return count
}

// GetToken returns the next available (accountEntry, idToken) using round-robin.
// Prefers accounts that already have a valid token. Accounts without tokens
// get an async refresh kicked off and are skipped (non-blocking).
// Falls back to blocking refresh only if ALL accounts lack tokens.
func (p *Pool) GetToken() *AccountEntry {
	p.mu.RLock()
	accounts := p.accounts
	n := len(accounts)
	p.mu.RUnlock()

	if n == 0 {
		return nil
	}

	now := time.Now()
	var noTokenEntries []*AccountEntry // fallback: accounts without token

	// Determine scheduling mode
	mode, _ := config.PoolSchedulingMode.Load().(string)
	if mode == "" {
		mode = "deplete_first"
	}

	// For deplete_first: track the best low-quota fallback in case all accounts are ≤ 10%
	var lowQuotaFallback *AccountEntry

	// Pass 1: prefer accounts with tokens
	for tried := 0; tried < n; tried++ {
		var idx int
		if mode == "deplete_first" {
			// Don't auto-increment; use current index
			idx = int(p.index.Load()) % n
		} else {
			// Round-robin: advance index each time
			idx = int(p.index.Add(1)-1) % n
		}

		p.mu.RLock()
		if idx >= len(p.accounts) {
			p.mu.RUnlock()
			if mode == "deplete_first" {
				p.index.Add(1)
			}
			continue
		}
		entry := p.accounts[idx]
		status := entry.Status
		cooldown := entry.CooldownUntil
		hasToken := entry.IDToken != ""
		quota := entry.QuotaRemaining
		p.mu.RUnlock()

		if status != "active" || now.Before(cooldown) {
			if mode == "deplete_first" {
				p.index.Add(1) // skip unavailable, move to next
			}
			continue
		}

		if hasToken {
			if mode == "deplete_first" && quota <= 10 {
				// Track the best low-quota account as fallback
				if lowQuotaFallback == nil || quota > lowQuotaFallback.QuotaRemaining {
					lowQuotaFallback = entry
				}
				p.index.Add(1)
				continue
			}
			return entry
		}

		// No token — kick off async refresh if not already refreshing
		noTokenEntries = append(noTokenEntries, entry)
		if _, loaded := p.refreshing.LoadOrStore(entry.ID, true); !loaded {
			go func(e *AccountEntry) {
				defer p.refreshing.Delete(e.ID)
				_, err := p.RefreshAccount(e)
				if err != nil {
					slog.Warn("async token refresh failed", "email", e.Email, "error", err)
					p.MarkFail(e, 0)
				}
			}(entry)
		}
		if mode == "deplete_first" {
			p.index.Add(1) // no token, move to next
		}
	}

	// Pass 2: all accounts lack tokens — try each one as blocking fallback
	// Use a total deadline to avoid blocking for O(n*10s)
	deadline := time.Now().Add(15 * time.Second)
	for _, noTokenEntry := range noTokenEntries {
		if time.Now().After(deadline) {
			slog.Warn("pass 2 deadline exceeded, giving up")
			break
		}

		// Wait for async refresh if already in progress
		if _, alreadyRefreshing := p.refreshing.Load(noTokenEntry.ID); alreadyRefreshing {
			slog.Info("waiting for in-flight refresh", "email", noTokenEntry.Email)
			for i := 0; i < 100; i++ { // wait up to ~10s (Cognito can be slow)
				if time.Now().After(deadline) {
					break
				}
				time.Sleep(100 * time.Millisecond)
				if _, still := p.refreshing.Load(noTokenEntry.ID); !still {
					break
				}
			}
			// Check if token is now available
			p.mu.RLock()
			hasToken := noTokenEntry.IDToken != ""
			p.mu.RUnlock()
			if hasToken {
				return noTokenEntry
			}
			// Failed — try next account
			continue
		}

		// No one is refreshing — do it ourselves (atomically claim the slot)
		// Skip if deadline is too close (RefreshAccount can take up to 30s).
		// NOTE: This is a best-effort deadline. If remaining > 5s, we allow one blocking
		// refresh attempt that may exceed the deadline. The hard upper bound is the
		// Cognito 30s timeout in cognito.go, not this deadline.
		if time.Until(deadline) < 5*time.Second {
			slog.Warn("pass 2 deadline too close, skipping blocking refresh", "email", noTokenEntry.Email)
			continue
		}
		if _, loaded := p.refreshing.LoadOrStore(noTokenEntry.ID, true); loaded {
			// Race: someone else just started; wait briefly
			slog.Info("refresh race, waiting briefly", "email", noTokenEntry.Email)
			remaining := time.Until(deadline)
			if remaining > 3*time.Second {
				remaining = 3 * time.Second
			}
			time.Sleep(remaining)
			p.mu.RLock()
			hasToken := noTokenEntry.IDToken != ""
			p.mu.RUnlock()
			if hasToken {
				return noTokenEntry
			}
			continue
		}

		slog.Info("blocking on refresh", "email", noTokenEntry.Email)
		_, err := p.RefreshAccount(noTokenEntry)
		p.refreshing.Delete(noTokenEntry.ID)
		if err != nil {
			slog.Warn("blocking refresh failed", "email", noTokenEntry.Email, "error", err)
			p.mu.Lock()
			noTokenEntry.Status = "error"
			p.mu.Unlock()
			_ = store.UpdateAccountStatus(noTokenEntry.ID, "error", err.Error())
			continue // try next account instead of giving up
		}
		return noTokenEntry
	}

	// deplete_first fallback: if all token-bearing accounts had low quota,
	// use the best one rather than returning nil
	if lowQuotaFallback != nil {
		return lowQuotaFallback
	}

	return nil
}

// RefreshAccount performs SRP login and updates tokens.
func (p *Pool) RefreshAccount(entry *AccountEntry) (*TokenResult, error) {
	slog.Info("refreshing token", "email", entry.Email)

	// Try refresh token first
	if entry.RefreshToken != "" {
		result, err := RefreshWithToken(entry.RefreshToken)
		if err == nil {
			p.mu.Lock()
			entry.IDToken = result.IDToken
			entry.AccessToken = result.AccessToken
			entry.FailCount = 0
			p.mu.Unlock()

			_ = store.UpdateAccountTokens(entry.ID, result.IDToken, result.AccessToken, entry.RefreshToken)
			return result, nil
		}
		slog.Warn("refresh token failed, falling back to SRP", "email", entry.Email, "error", err)
	}

	// Fall back to SRP login
	result, err := Login(entry.Email, entry.Password)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	entry.IDToken = result.IDToken
	entry.AccessToken = result.AccessToken
	if result.RefreshToken != "" {
		entry.RefreshToken = result.RefreshToken
	}
	entry.FailCount = 0
	p.mu.Unlock()

	refreshTok := entry.RefreshToken
	if result.RefreshToken != "" {
		refreshTok = result.RefreshToken
	}
	_ = store.UpdateAccountTokens(entry.ID, result.IDToken, result.AccessToken, refreshTok)

	return result, nil
}

// InvalidateToken clears the cached token for an account (call on 401).
func (p *Pool) InvalidateToken(entry *AccountEntry) {
	p.mu.Lock()
	entry.IDToken = ""
	entry.AccessToken = ""
	p.mu.Unlock()
}

// MarkSuccess resets failure count and triggers async quota refresh (throttled per-account).
func (p *Pool) MarkSuccess(entry *AccountEntry, tokensUsed int) {
	p.mu.Lock()
	entry.FailCount = 0
	p.mu.Unlock()
	_ = store.IncrementAccountStats(entry.ID, tokensUsed)

	// Async quota refresh: skip if this account was checked within the last 60s
	const quotaCheckInterval = 60 * time.Second
	if last, ok := p.lastQuotaCheck.Load(entry.ID); ok {
		if t, _ := last.(time.Time); !t.IsZero() && time.Since(t) < quotaCheckInterval {
			return
		}
	}

	p.mu.RLock()
	token := entry.IDToken
	p.mu.RUnlock()
	if token == "" {
		return
	}

	// Dedup: only one success-path quota goroutine per account (separate from MarkFail's map)
	if _, already := p.successQuotaChk.LoadOrStore(entry.ID, true); already {
		return
	}

	go func(entryID uint, email, idToken string) {
		defer p.successQuotaChk.Delete(entryID)

		quota, err := FetchQuota(idToken)
		if err != nil {
			slog.Debug("post-request quota check failed", "email", email, "error", err)
			return // don't update lastQuotaCheck so next request retries sooner
		}

		// Only stamp throttle on successful fetch
		p.lastQuotaCheck.Store(entryID, time.Now())

		// Update DB
		_ = store.UpdateAccountQuota(entryID, quota.Plan, quota.Used, quota.Remaining)

		// Update in-memory entry (look up fresh pointer in case Reload replaced it)
		p.mu.Lock()
		for _, e := range p.accounts {
			if e.ID == entryID {
				e.QuotaRemaining = quota.Remaining
				break
			}
		}
		p.mu.Unlock()

		// Auto-disable if quota exhausted
		if quota.Remaining <= 0 {
			cooldown := time.Now().Add(30 * 24 * time.Hour)
			msg := fmt.Sprintf("quota exhausted (%.1f%% used), auto-recover in 30 days", quota.Used)
			p.mu.Lock()
			for _, e := range p.accounts {
				if e.ID == entryID {
					e.Status = "disabled"
					e.CooldownUntil = cooldown
					break
				}
			}
			p.mu.Unlock()
			_ = store.UpdateAccountStatusWithCooldown(entryID, "disabled", msg, cooldown)
			slog.Warn("account auto-disabled after request, zero quota", "email", email)
		}
	}(entry.ID, entry.Email, token)
}

// MarkFail records a non-401 failure. After MaxFailCount consecutive failures,
// immediately marks account as error with cooldown, then asynchronously checks
// quota to potentially upgrade to disabled (30-day cooldown) if quota is exhausted.
func (p *Pool) MarkFail(entry *AccountEntry, statusCode int) {
	maxFail := config.C.Pool.MaxFailCount
	cooldownSec := config.C.Pool.CooldownSeconds

	var shouldPersist bool
	var idTokenSnapshot string
	var cooldownSnapshot time.Time

	p.mu.Lock()
	// Don't downgrade a disabled account to error
	if entry.Status == "disabled" {
		p.mu.Unlock()
		return
	}
	entry.FailCount++
	if entry.FailCount >= maxFail {
		// Immediately mark error + cooldown so GetToken() skips this account
		entry.CooldownUntil = time.Now().Add(time.Duration(cooldownSec) * time.Second)
		entry.Status = "error"
		entry.FailCount = 0
		shouldPersist = true
		idTokenSnapshot = entry.IDToken
		cooldownSnapshot = entry.CooldownUntil
	}
	p.mu.Unlock()

	if !shouldPersist {
		return
	}

	slog.Warn("account marked error after consecutive failures",
		"email", entry.Email, "status_code", statusCode,
		"cooldown_seconds", cooldownSec)
	_ = store.UpdateAccountStatusWithCooldown(entry.ID, "error",
		fmt.Sprintf("consecutive failures (last status: %d)", statusCode),
		cooldownSnapshot)

	// Async quota check: if quota exhausted, upgrade to disabled (30-day cooldown)
	// Use quotaChecking map to prevent duplicate goroutines for the same account
	if idTokenSnapshot != "" {
		if _, already := p.quotaChecking.LoadOrStore(entry.ID, true); !already {
			go func(entryID uint, email, token string) {
				defer p.quotaChecking.Delete(entryID)
				quota, err := FetchQuota(token)
				if err != nil || quota.Remaining > 0 {
					return
				}
				cooldown := time.Now().Add(30 * 24 * time.Hour)
				msg := fmt.Sprintf("quota exhausted (%.1f%% used), auto-recover in 30 days", quota.Used)

				// Look up fresh entry by ID (Reload may have replaced pointers)
				p.mu.Lock()
				for _, e := range p.accounts {
					if e.ID == entryID {
						e.Status = "disabled"
						e.CooldownUntil = cooldown
						e.QuotaRemaining = quota.Remaining
						break
					}
				}
				p.mu.Unlock()

				// Update only quota values in DB (preserve plan) so frontend shows accurate data
				_ = store.UpdateAccountQuotaUsage(entryID, quota.Used, quota.Remaining)
				_ = store.UpdateAccountStatusWithCooldown(entryID, "disabled", msg, cooldown)
				slog.Warn("account upgraded to disabled due to zero quota",
					"email", email, "quota_used", quota.Used)
			}(entry.ID, entry.Email, idTokenSnapshot)
		}
	}
}

// GetEntryByID finds an account entry by database ID.
func (p *Pool) GetEntryByID(id uint) *AccountEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, entry := range p.accounts {
		if entry.ID == id {
			return entry
		}
	}
	return nil
}

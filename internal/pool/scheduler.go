package pool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/store"
)

// batchOffset tracks the rolling offset for RefreshTokensBatch.
var batchOffset atomic.Uint64

// QuotaInfo represents billing quota info from ThisOrThis API.
type QuotaInfo struct {
	Plan      string
	Used      float64
	Remaining float64
}

// FetchQuota queries the /billing endpoint for an account's quota.
func FetchQuota(idToken string) (*QuotaInfo, error) {
	apiBase := config.C.ThisOrThis.APIBase
	url := apiBase + "/billing"

	payload, _ := json.Marshal(map[string]string{"action": "status"})
	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+idToken)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("billing API returned status %d", resp.StatusCode)
	}

	var result struct {
		Plan    string `json:"plan"`
		Monthly struct {
			PercentUsed      float64 `json:"percent_used"`
			PercentRemaining float64 `json:"percent_remaining"`
		} `json:"monthly"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &QuotaInfo{
		Plan:      result.Plan,
		Used:      result.Monthly.PercentUsed,
		Remaining: result.Monthly.PercentRemaining,
	}, nil
}

// RefreshAllQuotas refreshes quota info for all active accounts.
func RefreshAllQuotas() {
	slog.Info("starting quota refresh for all accounts")
	accounts, err := store.GetActiveAccounts()
	if err != nil {
		slog.Error("failed to load accounts for quota refresh", "error", err)
		return
	}

	for _, acc := range accounts {
		token := acc.IDToken
		if token == "" {
			continue
		}

		quota, err := FetchQuota(token)
		if err != nil {
			slog.Warn("failed to fetch quota", "email", acc.Email, "error", err)
			continue
		}

		_ = store.UpdateAccountQuota(acc.ID, quota.Plan, quota.Used, quota.Remaining)
		slog.Debug("quota updated", "email", acc.Email, "used", quota.Used, "remaining", quota.Remaining)

		// Auto-disable accounts with no remaining quota (monthly reset in ~30 days)
		if quota.Remaining <= 0 {
			cooldown := time.Now().Add(30 * 24 * time.Hour)
			_ = store.UpdateAccountStatusWithCooldown(acc.ID, "disabled", "quota exhausted, auto-recover in 30 days", cooldown)
			slog.Info("account auto-disabled due to zero quota",
				"email", acc.Email, "cooldown_until", cooldown.Format(time.RFC3339))
		}
	}

	Global.Reload()
	slog.Info("quota refresh completed", "count", len(accounts))
}

// RefreshAccount wraps the Login function for external use.
func RefreshAccount(entry *AccountEntry) (*TokenResult, error) {
	if entry.RefreshToken != "" {
		result, err := RefreshWithToken(entry.RefreshToken)
		if err == nil {
			return result, nil
		}
	}
	return Login(entry.Email, entry.Password)
}

// RefreshAllTokens refreshes tokens for all active accounts.
func RefreshAllTokens() {
	slog.Info("starting token refresh for all accounts")
	accounts, err := store.GetActiveAccounts()
	if err != nil {
		slog.Error("failed to load accounts for token refresh", "error", err)
		return
	}

	refreshed := 0
	for _, acc := range accounts {
		if acc.RefreshToken == "" {
			continue
		}

		result, err := RefreshWithToken(acc.RefreshToken)
		if err != nil {
			slog.Warn("failed to refresh token", "email", acc.Email, "error", err)
			continue
		}

		_ = store.UpdateAccountTokens(acc.ID, result.IDToken, result.AccessToken, acc.RefreshToken)
		refreshed++
	}

	Global.Reload()
	slog.Info("token refresh completed", "refreshed", refreshed, "total", len(accounts))
}

// RefreshTokensBatch refreshes tokens for a rolling batch of accounts.
// Each call picks up where the last one left off, refreshing batchSize accounts.
func RefreshTokensBatch(batchSize int) {
	accounts, err := store.GetActiveAccounts()
	if err != nil {
		slog.Error("failed to load accounts for batch token refresh", "error", err)
		return
	}

	n := len(accounts)
	if n == 0 {
		return
	}

	offset := int(batchOffset.Add(uint64(batchSize))-uint64(batchSize)) % n
	refreshed := 0

	for i := 0; i < batchSize && i < n; i++ {
		idx := (offset + i) % n
		acc := accounts[idx]

		if acc.RefreshToken == "" {
			continue
		}

		result, err := RefreshWithToken(acc.RefreshToken)
		if err != nil {
			slog.Warn("batch refresh failed", "email", acc.Email, "error", err)
			continue
		}

		_ = store.UpdateAccountTokens(acc.ID, result.IDToken, result.AccessToken, acc.RefreshToken)
		refreshed++
	}

	if refreshed > 0 {
		Global.Reload()
	}
	slog.Info("batch token refresh completed", "refreshed", refreshed, "batch_size", batchSize, "offset", offset)
}

package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/pool"
)

var httpClient *http.Client

func init() {
	httpClient = &http.Client{Timeout: 120 * time.Second}
}

// InitHTTPClient re-initializes the HTTP client with configured timeout.
// Must be called after config.Load().
func InitHTTPClient() {
	timeout := config.C.ThisOrThis.HTTPTimeoutSecs
	if timeout <= 0 {
		timeout = 120
	}
	httpClient = &http.Client{Timeout: time.Duration(timeout) * time.Second}
}

var headersTemplate = map[string]string{
	"User-Agent":       "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36",
	"Referer":          "https://thisorthis.ai/",
	"sec-ch-ua":        `"Not:A-Brand";v="99", "Google Chrome";v="145", "Chromium";v="145"`,
	"sec-ch-ua-mobile": "?0",
	"sec-ch-ua-platform": `"Windows"`,
	"Accept":           "application/json, text/plain, */*",
	"Accept-Language":  "zh-CN,zh;q=0.9",
	"Content-Type":     "application/json",
}

// ComparisonRequest is the payload sent to ThisOrThis.ai.
type ComparisonRequest struct {
	PromptText     string            `json:"prompt_text"`
	ComparisonType string            `json:"comparison_type"`
	Models         []ThisOrThisModel `json:"models"`
	Attachments    []interface{}     `json:"attachments"`
	IsPrivate      bool              `json:"is_private"`
	SaveSelection  bool              `json:"save_selection"`
}

// ComparisonResponse represents the ThisOrThis.ai comparison response.
type ComparisonResponse struct {
	ComparisonID string `json:"comparison_id"`
}

// StatusResponse represents the polling status response.
type StatusResponse struct {
	Responses []ModelResponse `json:"responses"`
}

type ModelResponse struct {
	Status     string `json:"status"` // pending | complete | failed
	Content    string `json:"content"`
	TokensUsed int    `json:"tokens_used"`
}

// CreateComparison sends a comparison request to ThisOrThis.ai.
func CreateComparison(ctx context.Context, idToken string, prompt string, models []ThisOrThisModel) (*ComparisonResponse, int, error) {
	apiBase := config.C.ThisOrThis.APIBase
	url := apiBase + "/comparison"

	payload := ComparisonRequest{
		PromptText:     prompt,
		ComparisonType: "text",
		Models:         models,
		Attachments:    []interface{}{},
		IsPrivate:      false,
		SaveSelection:  false,
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}

	for k, v := range headersTemplate {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", "Bearer "+idToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 || resp.StatusCode == 201 {
		var result ComparisonResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, resp.StatusCode, err
		}
		return &result, resp.StatusCode, nil
	}

	return nil, resp.StatusCode, fmt.Errorf("comparison failed with status %d", resp.StatusCode)
}

// ContinueComparison sends a continuation message to an existing comparison session.
// This uses the same comparison_id, so the model retains full context from prior turns.
func ContinueComparison(ctx context.Context, idToken string, comparisonID string, message string, models []ThisOrThisModel) (*ComparisonResponse, int, error) {
	apiBase := config.C.ThisOrThis.APIBase
	url := apiBase + "/comparison/" + comparisonID

	payload := ComparisonRequest{
		PromptText:     message,
		ComparisonType: "text",
		Models:         models,
		Attachments:    []interface{}{},
		IsPrivate:      false,
		SaveSelection:  false,
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}

	for k, v := range headersTemplate {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", "Bearer "+idToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 || resp.StatusCode == 201 {
		var result ComparisonResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, resp.StatusCode, err
		}
		// The response may return the same or a new comparison_id
		if result.ComparisonID == "" {
			result.ComparisonID = comparisonID
		}
		return &result, resp.StatusCode, nil
	}

	return nil, resp.StatusCode, fmt.Errorf("continue comparison failed with status %d", resp.StatusCode)
}

// PollStatus polls the comparison status until complete or timeout.
func PollStatus(ctx context.Context, idToken string, comparisonID string) (*StatusResponse, error) {
	apiBase := config.C.ThisOrThis.APIBase
	url := apiBase + "/comparison/" + comparisonID + "/status"

	maxRetries := config.C.ThisOrThis.PollMaxRetries
	if maxRetries <= 0 {
		maxRetries = 150
	}
	intervalSecs := config.C.ThisOrThis.PollIntervalSecs
	if intervalSecs <= 0 {
		intervalSecs = 2
	}
	interval := time.Duration(intervalSecs) * time.Second

	// Hard deadline: retries × interval, so 150×2s = 5 minutes wall-clock max
	deadline := time.Now().Add(time.Duration(maxRetries*intervalSecs) * time.Second)

	for i := 0; i < maxRetries; i++ {
		// Check hard deadline
		if time.Now().After(deadline) {
			break
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		// Per-poll-request timeout (30s) to avoid a single request hanging forever
		pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
		req, err := http.NewRequestWithContext(pollCtx, "GET", url, nil)
		if err != nil {
			pollCancel()
			return nil, err
		}

		for k, v := range headersTemplate {
			req.Header.Set(k, v)
		}
		req.Header.Set("Authorization", "Bearer "+idToken)

		resp, err := httpClient.Do(req)
		if err != nil {
			pollCancel()
			// If parent context was cancelled, return immediately
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.Warn("poll network error", "retry", i+1, "error", err)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(interval):
			}
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		pollCancel() // Release per-poll context after response is read

		if readErr != nil {
			slog.Warn("poll body read error", "error", readErr)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(interval):
			}
			continue
		}

		if resp.StatusCode == 401 {
			return nil, fmt.Errorf("token expired during polling")
		}

		// Fast-fail on client errors that won't resolve with retries
		if resp.StatusCode == 400 || resp.StatusCode == 404 || resp.StatusCode == 422 {
			return nil, fmt.Errorf("poll failed with status %d", resp.StatusCode)
		}

		if resp.StatusCode == 200 {
			var result StatusResponse
			if err := json.Unmarshal(respBody, &result); err != nil {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(interval):
				}
				continue
			}

			allComplete := true
			anyFailed := false
			for _, r := range result.Responses {
				if r.Status == "failed" {
					anyFailed = true
				}
				if r.Status != "complete" {
					allComplete = false
				}
			}

			if allComplete && len(result.Responses) > 0 {
				return &result, nil
			}
			if anyFailed {
				return nil, fmt.Errorf("comparison failed")
			}
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}

	elapsed := time.Duration(maxRetries*intervalSecs) * time.Second
	slog.Warn("comparison polling timeout", "deadline", elapsed, "comparison_id", comparisonID)
	return nil, fmt.Errorf("comparison timeout after %v", elapsed)
}

// ExecuteComparison is the main orchestration: get token → create → poll → return.
// Returns (statusResult, entry, comparisonID, tokensUsed, error).
func ExecuteComparison(ctx context.Context, prompt string, models []ThisOrThisModel) (*StatusResponse, *pool.AccountEntry, string, int, error) {
	p := pool.Global

	maxAttempts := p.Available() + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	for attempt := 0; attempt < maxAttempts; attempt++ {
		entry := p.GetToken()
		if entry == nil {
			return nil, nil, "", 0, fmt.Errorf("no available accounts")
		}

		slog.Info("trying account", "email", entry.Email, "attempt", attempt+1)

		result, statusCode, err := CreateComparison(ctx, entry.IDToken, prompt, models)
		if err == nil && result != nil {
			// Success — now poll
			slog.Info("comparison created", "id", result.ComparisonID, "email", entry.Email)
			p.MarkSuccess(entry, 0)

			statusResult, pollErr := PollStatus(ctx, entry.IDToken, result.ComparisonID)
			if pollErr != nil {
				// If token expired during poll, try refreshing
				if pollErr.Error() == "token expired during polling" {
					slog.Warn("token expired during poll, refreshing", "email", entry.Email)
					p.InvalidateToken(entry)
					tokenResult, refreshErr := p.RefreshAccount(entry)
					if refreshErr != nil {
						continue
					}
					statusResult, pollErr = PollStatus(ctx, tokenResult.IDToken, result.ComparisonID)
					if pollErr != nil {
						continue
					}
				} else {
					return nil, entry, "", 0, pollErr
				}
			}

			// Extract tokens used
			tokensUsed := 0
			if statusResult != nil {
				for _, r := range statusResult.Responses {
					if r.Status == "complete" {
						tokensUsed = r.TokensUsed
						break
					}
				}
			}
			p.MarkSuccess(entry, tokensUsed)
			return statusResult, entry, result.ComparisonID, tokensUsed, nil
		}

		if statusCode == 401 {
			slog.Warn("401 expired, refreshing", "email", entry.Email)
			p.InvalidateToken(entry)
			_, refreshErr := p.RefreshAccount(entry)
			if refreshErr != nil {
				continue
			}
			// Retry with refreshed token
			result2, statusCode2, err2 := CreateComparison(ctx, entry.IDToken, prompt, models)
			if err2 == nil && result2 != nil {
				slog.Info("comparison created after refresh", "id", result2.ComparisonID)
				statusResult, pollErr := PollStatus(ctx, entry.IDToken, result2.ComparisonID)
				if pollErr != nil {
					continue
				}
				tokensUsed := 0
				for _, r := range statusResult.Responses {
					if r.Status == "complete" {
						tokensUsed = r.TokensUsed
						break
					}
				}
				p.MarkSuccess(entry, tokensUsed)
				return statusResult, entry, result2.ComparisonID, tokensUsed, nil
			}
			slog.Warn("still failed after refresh", "status", statusCode2)
			p.InvalidateToken(entry)
			continue
		}

		// Client errors (400, 404, 422) — likely request/parameter issue, don't penalize account
		if statusCode == 400 || statusCode == 404 || statusCode == 422 {
			slog.Warn("client error, not penalizing account", "email", entry.Email, "status", statusCode)
			return nil, entry, "", 0, fmt.Errorf("comparison failed with client error %d", statusCode)
		}

		// Server/rate-limit errors (429, 500, etc.) — penalize account
		slog.Warn("request failed", "email", entry.Email, "status", statusCode)
		p.MarkFail(entry, statusCode)
	}

	return nil, nil, "", 0, fmt.Errorf("all accounts exhausted")
}

// ExtractContent extracts content and tokens_used from a StatusResponse.
func ExtractContent(resp *StatusResponse) (string, int, error) {
	for _, r := range resp.Responses {
		if r.Status == "complete" {
			return r.Content, r.TokensUsed, nil
		}
	}
	return "", 0, fmt.Errorf("no completed response")
}

// UsageStats holds calculated token usage for a request.
type UsageStats struct {
	PromptTokens        int // estimated input tokens
	CompletionTokens    int // estimated output tokens
	UpstreamTotalTokens int // raw tokens_used from upstream
}

// CalcUsage splits the upstream total tokens into prompt/completion estimates.
// promptText is the full prompt sent to upstream; content is the output text;
// upstreamTotal is the raw tokens_used from the upstream API.
func CalcUsage(promptText, content string, upstreamTotal int) UsageStats {
	promptEst := EstimateTokenCount(promptText)
	completionEst := upstreamTotal - promptEst
	if completionEst <= 0 {
		// Fallback: estimate from actual output content
		completionEst = EstimateTokenCount(content)
		if completionEst == 0 && len(content) > 0 {
			completionEst = 1
		}
	}
	return UsageStats{
		PromptTokens:        promptEst,
		CompletionTokens:    completionEst,
		UpstreamTotalTokens: upstreamTotal,
	}
}

// EstimateTokenCount estimates the token count of a string using character-class
// weighting. ASCII text averages ~0.25 tokens/char; CJK/emoji averages ~1.5 tokens/char.
func EstimateTokenCount(s string) int {
	ascii := 0
	other := 0
	for _, r := range s {
		if r <= 0x7F {
			ascii++
		} else {
			other++
		}
	}
	est := float64(ascii)*0.25 + float64(other)*1.5
	if est < 1 && len(s) > 0 {
		return 1
	}
	return int(est)
}

// ExecuteWithContinuation wraps ExecuteComparison with automatic continuation
// for upstream APIs that cap output at ~4000 tokens per response.
// When the model's output hits the token threshold, it automatically sends a
// follow-up request to continue generation and concatenates the results.
//
// Stateful continuation: rounds 2+ use ContinueComparison (POST /comparison/{id})
// with the same account and comparison_id, so the model retains full context.
// Falls back to creating a new comparison if the stateful approach fails.
//
// Returns (content, entry, tokensUsed, truncated, error).
// truncated=true means max continuations or timeout was reached before the model finished.
func ExecuteWithContinuation(ctx context.Context, promptText string, models []ThisOrThisModel) (string, *pool.AccountEntry, int, bool, error) {
	// If anti-truncation mode is disabled, just do a single request
	if !config.AntiTruncation.Load() {
		statusResult, entry, _, tokensUsed, err := ExecuteComparison(ctx, promptText, models)
		if err != nil {
			return "", entry, 0, false, err
		}
		content, _, extractErr := ExtractContent(statusResult)
		if extractErr != nil {
			return "", entry, tokensUsed, false, extractErr
		}
		return content, entry, tokensUsed, false, nil
	}

	threshold := config.C.ThisOrThis.ContinuationThreshold
	if threshold <= 0 {
		threshold = 3800
	}
	maxRounds := config.C.ThisOrThis.MaxContinuations
	if maxRounds <= 0 {
		maxRounds = 10
	}
	timeoutSecs := config.C.ThisOrThis.ContinuationTimeoutSecs
	if timeoutSecs <= 0 {
		timeoutSecs = 600
	}
	deadline := time.Now().Add(time.Duration(timeoutSecs) * time.Second)

	var fullContent string
	var lastEntry *pool.AccountEntry
	totalTokens := 0
	truncated := false

	// State for stateful continuation across rounds
	var firstEntry *pool.AccountEntry // account used in round 1
	var comparisonID string           // comparison_id from round 1

	for round := 0; round <= maxRounds; round++ {
		// Check total time budget (skip for round 0 — always allow at least one request)
		if round > 0 && time.Now().After(deadline) {
			slog.Warn("continuation timeout reached",
				"round", round, "total_tokens", totalTokens, "elapsed_limit_secs", timeoutSecs)
			truncated = true
			break
		}

		var statusResult *StatusResponse
		var entry *pool.AccountEntry
		var tokensUsed int
		var err error

		if round == 0 {
			// Round 1: create a new comparison
			var cid string
			statusResult, entry, cid, tokensUsed, err = ExecuteComparison(ctx, promptText, models)
			if err != nil {
				return "", entry, 0, false, err
			}
			firstEntry = entry
			lastEntry = entry
			comparisonID = cid
		} else {
			// Round 2+: try stateful continuation first
			var nextCID string
			statusResult, entry, nextCID, tokensUsed, err = executeContinuationRound(
				ctx, firstEntry, comparisonID, models, promptText, fullContent,
			)
			if err != nil {
				slog.Warn("continuation round failed, returning partial content",
					"round", round+1, "tokens_so_far", totalTokens, "error", err)
				truncated = true
				return fullContent, lastEntry, totalTokens, truncated, nil
			}
			// Update anchors for next round
			if nextCID != "" {
				comparisonID = nextCID
			}
			if entry != nil {
				firstEntry = entry
			}
			lastEntry = entry
		}

		content, _, extractErr := ExtractContent(statusResult)
		if extractErr != nil {
			if fullContent != "" {
				truncated = true
				return fullContent, lastEntry, totalTokens, truncated, nil
			}
			return "", lastEntry, totalTokens, false, extractErr
		}

		fullContent += content
		totalTokens += tokensUsed

		// Short content guard: if a continuation round returns very little content,
		// the model has likely finished naturally. Don't continue.
		contentRunes := len([]rune(content))
		if round > 0 && contentRunes < 200 {
			slog.Info("continuation stopped: short response detected",
				"round", round+1, "content_runes", contentRunes)
			break
		}

		// Estimate output tokens: tokensUsed (total from upstream) minus estimated prompt tokens.
		promptTokenEst := EstimateTokenCount(promptText)
		if round > 0 {
			// For continuation rounds, the prompt is just the continuation message
			promptTokenEst = EstimateTokenCount("Continue generating from where you left off. Do not repeat previous content.")
		}
		outputTokenEst := tokensUsed - promptTokenEst
		if outputTokenEst < 0 {
			outputTokenEst = EstimateTokenCount(content)
		}

		slog.Info("continuation check",
			"round", round+1, "tokens_used", tokensUsed, "prompt_est", promptTokenEst,
			"output_est", outputTokenEst, "threshold", threshold, "content_runes", contentRunes)

		if outputTokenEst < threshold {
			break
		}

		// Safety: don't exceed max rounds
		if round >= maxRounds {
			slog.Info("max continuations reached", "rounds", round+1, "total_tokens", totalTokens)
			truncated = true
			break
		}

		slog.Info("auto-continuing truncated response",
			"round", round+1, "output_tokens_est", outputTokenEst, "total_content_len", len(fullContent))
	}

	if len(fullContent) > 0 {
		slog.Info("continuation complete", "total_tokens", totalTokens, "content_length", len(fullContent), "truncated", truncated)
	}

	return fullContent, lastEntry, totalTokens, truncated, nil
}

// executeContinuationRound attempts stateful continuation using ContinueComparison.
// If the stateful approach fails (token expired, API error), it falls back to
// creating a new comparison with prompt tail reconstruction.
// Returns (statusResult, entry, nextComparisonID, tokensUsed, error).
// nextComparisonID should be used to update the caller's comparisonID for subsequent rounds.
func executeContinuationRound(
	ctx context.Context,
	firstEntry *pool.AccountEntry,
	comparisonID string,
	models []ThisOrThisModel,
	originalPrompt string,
	fullContentSoFar string,
) (*StatusResponse, *pool.AccountEntry, string, int, error) {
	p := pool.Global
	continueMsg := "Continue generating from where you left off. Do not repeat previous content."

	// Try stateful continuation with the original account
	if firstEntry != nil && comparisonID != "" && firstEntry.IDToken != "" {
		slog.Info("attempting stateful continuation",
			"email", firstEntry.Email, "comparison_id", comparisonID)

		contResult, statusCode, err := ContinueComparison(ctx, firstEntry.IDToken, comparisonID, continueMsg, models)
		if err == nil && contResult != nil {
			slog.Info("stateful continuation created", "comparison_id", contResult.ComparisonID)
			statusResult, pollErr := PollStatus(ctx, firstEntry.IDToken, contResult.ComparisonID)
			if pollErr == nil {
				tokensUsed := 0
				for _, r := range statusResult.Responses {
					if r.Status == "complete" {
						tokensUsed = r.TokensUsed
						break
					}
				}
				p.MarkSuccess(firstEntry, tokensUsed)
				return statusResult, firstEntry, contResult.ComparisonID, tokensUsed, nil
			}

			// Poll failed — maybe token expired during poll
			if pollErr.Error() == "token expired during polling" {
				slog.Warn("token expired during stateful continuation poll, trying refresh",
					"email", firstEntry.Email)
				p.InvalidateToken(firstEntry)
				tokenResult, refreshErr := p.RefreshAccount(firstEntry)
				if refreshErr == nil {
					statusResult, pollErr = PollStatus(ctx, tokenResult.IDToken, contResult.ComparisonID)
					if pollErr == nil {
						tokensUsed := 0
						for _, r := range statusResult.Responses {
							if r.Status == "complete" {
								tokensUsed = r.TokensUsed
								break
							}
						}
						p.MarkSuccess(firstEntry, tokensUsed)
						return statusResult, firstEntry, contResult.ComparisonID, tokensUsed, nil
					}
				}
			}
			slog.Warn("stateful continuation poll failed", "error", pollErr)
		}

		// ContinueComparison failed — try refreshing token and retry once
		if statusCode == 401 {
			slog.Warn("stateful continuation got 401, refreshing token", "email", firstEntry.Email)
			p.InvalidateToken(firstEntry)
			tokenResult, refreshErr := p.RefreshAccount(firstEntry)
			if refreshErr == nil {
				contResult2, _, err2 := ContinueComparison(ctx, tokenResult.IDToken, comparisonID, continueMsg, models)
				if err2 == nil && contResult2 != nil {
					statusResult, pollErr := PollStatus(ctx, tokenResult.IDToken, contResult2.ComparisonID)
					if pollErr == nil {
						tokensUsed := 0
						for _, r := range statusResult.Responses {
							if r.Status == "complete" {
								tokensUsed = r.TokensUsed
								break
							}
						}
						p.MarkSuccess(firstEntry, tokensUsed)
						return statusResult, firstEntry, contResult2.ComparisonID, tokensUsed, nil
					}
				}
			}
		}

		slog.Warn("stateful continuation failed, falling back to new comparison",
			"email", firstEntry.Email, "status_code", statusCode)
	}

	// Fallback: create a new comparison with prompt tail reconstruction
	tailContent := fullContentSoFar
	runes := []rune(tailContent)
	if len(runes) > 2000 {
		tailContent = string(runes[len(runes)-2000:])
	}
	fallbackPrompt := originalPrompt + "\n\nAssistant: " + tailContent +
		"\n\nUser: Continue generating from where you left off. Do not repeat previous content.\n\nAssistant: "

	statusResult, entry, newCID, tokensUsed, err := ExecuteComparison(ctx, fallbackPrompt, models)
	return statusResult, entry, newCID, tokensUsed, err
}

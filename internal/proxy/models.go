package proxy

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/this2api/this2api/internal/config"
)

// ModelAliases maps old/alternate model names to current upstream identifiers.
// These are the hardcoded defaults; user-defined aliases from DB take precedence.
var ModelAliases = map[string]string{
	"claude-3-5-sonnet-20241022": "claude-sonnet-4-5",
	"claude-3-5-haiku-20241022":  "claude-haiku-4-5",
	"gpt-4-turbo":               "gpt-4o",
	"gpt-3.5-turbo":             "gpt-4o-mini",
}

// userAliases holds user-defined model aliases loaded from DB.
// Protected by userAliasesMu. Takes precedence over hardcoded ModelAliases.
var (
	userAliases   map[string]string
	userAliasesMu sync.RWMutex
)

// LoadUserAliases loads user-defined model aliases from the database into memory.
func LoadUserAliases(aliases map[string]string) {
	userAliasesMu.Lock()
	userAliases = aliases
	userAliasesMu.Unlock()
}

// ResolveModel maps an input model name to ThisOrThis.ai's model name.
// User-defined aliases take precedence, then hardcoded aliases, then pass through.
func ResolveModel(model string) string {
	// Check user-defined aliases first
	userAliasesMu.RLock()
	if mapped, ok := userAliases[model]; ok {
		userAliasesMu.RUnlock()
		return mapped
	}
	userAliasesMu.RUnlock()

	// Check hardcoded aliases
	if mapped, ok := ModelAliases[model]; ok {
		return mapped
	}
	return model // pass through — upstream validates
}

// --- Dynamic model list from upstream /allModels ---

type upstreamModel struct {
	Identifier string `json:"identifier"`
	ModelName  string `json:"model_name"`
	Provider   string `json:"provider"`
	Tier       string `json:"tier"` // free | pro
	OutputType string `json:"output_type"` // text | image
	Active     bool   `json:"active"`
	SortOrder  int    `json:"sort_order"`
}

type allModelsResponse struct {
	ModelList []upstreamModel `json:"modelList"`
}

// CachedModel holds a model's metadata for the /models endpoint.
type CachedModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Tier     string `json:"tier"`
}

var (
	cachedModels    []CachedModel
	modelsMu        sync.RWMutex
	lazyRefreshing  sync.Mutex      // prevents concurrent lazy refresh attempts
	lazyRefreshDone atomic.Bool     // set after first successful lazy refresh
)

// FetchUpstreamModels fetches the model list from the upstream /allModels endpoint.
// Requires a valid idToken. Only caches text-output models.
func FetchUpstreamModels(idToken string) error {
	apiBase := config.C.ThisOrThis.APIBase
	url := apiBase + "/allModels"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	for k, v := range headersTemplate {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", "Bearer "+idToken)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		slog.Warn("failed to fetch upstream models", "status", resp.StatusCode)
		return fmt.Errorf("upstream /allModels returned status %d", resp.StatusCode)
	}

	var result allModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	// Filter to active text models, sorted by sort_order
	var textModels []upstreamModel
	for _, m := range result.ModelList {
		if m.Active && m.OutputType == "text" {
			textModels = append(textModels, m)
		}
	}
	sort.Slice(textModels, func(i, j int) bool {
		return textModels[i].SortOrder < textModels[j].SortOrder
	})

	models := make([]CachedModel, 0, len(textModels))
	for _, m := range textModels {
		models = append(models, CachedModel{
			ID:       m.Identifier,
			Name:     m.ModelName,
			Provider: m.Provider,
			Tier:     m.Tier,
		})
	}

	modelsMu.Lock()
	cachedModels = models
	modelsMu.Unlock()
	lazyRefreshDone.Store(true) // cache populated, no more lazy attempts needed

	slog.Info("upstream models cached", "count", len(models))
	return nil
}

// ListModels returns cached model IDs. Falls back to alias keys if cache is empty.
func ListModels() []string {
	modelsMu.RLock()
	cached := cachedModels
	modelsMu.RUnlock()

	if len(cached) > 0 {
		ids := make([]string, len(cached))
		for i, m := range cached {
			ids[i] = m.ID
		}
		return ids
	}

	// Fallback: return alias keys (shouldn't happen after startup)
	keys := make([]string, 0, len(ModelAliases))
	for k := range ModelAliases {
		keys = append(keys, k)
	}
	return keys
}

// ListCachedModels returns the full cached model metadata.
// If cache is empty, attempts a one-time lazy refresh using getRefreshToken.
// Uses lazyRefreshing mutex to prevent thundering herd on concurrent requests.
func ListCachedModels() []CachedModel {
	modelsMu.RLock()
	result := make([]CachedModel, len(cachedModels))
	copy(result, cachedModels)
	modelsMu.RUnlock()

	if len(result) == 0 && getRefreshToken != nil && !lazyRefreshDone.Load() {
		// Only one goroutine enters the refresh path; others return empty immediately
		if lazyRefreshing.TryLock() {
			defer lazyRefreshing.Unlock()
			// Double-check after acquiring lock
			modelsMu.RLock()
			if len(cachedModels) > 0 {
				result = make([]CachedModel, len(cachedModels))
				copy(result, cachedModels)
				modelsMu.RUnlock()
				lazyRefreshDone.Store(true)
				return result
			}
			modelsMu.RUnlock()

			if token := getRefreshToken(); token != "" {
				slog.Info("model cache empty, attempting lazy refresh")
				if err := FetchUpstreamModels(token); err == nil {
					lazyRefreshDone.Store(true)
					modelsMu.RLock()
					result = make([]CachedModel, len(cachedModels))
					copy(result, cachedModels)
					modelsMu.RUnlock()
				}
			}
		}
	}
	return result
}

// getRefreshToken is a callback set by the main package to obtain a valid token
// for lazy model refresh. This avoids a circular dependency on the pool package.
var getRefreshToken func() string

// SetTokenProvider sets the callback used to get a token for lazy model refresh.
func SetTokenProvider(fn func() string) {
	getRefreshToken = fn
}

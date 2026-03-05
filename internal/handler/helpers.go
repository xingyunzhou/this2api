package handler

import (
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/this2api/this2api/internal/model"
	"github.com/this2api/this2api/internal/pool"
	"github.com/this2api/this2api/internal/proxy"
	"github.com/this2api/this2api/internal/store"
)

// requestLogParams holds all data needed for async logging, avoiding gin.Context in goroutines.
type requestLogParams struct {
	APIFormat     string
	Model         string
	ResolvedModel string
	Entry         *pool.AccountEntry
	Usage         proxy.UsageStats
	Err           error
	APIKeyID      *uint
	StartTime     time.Time
}

// logRequestAsync logs the API request to the database asynchronously.
func logRequestAsync(params requestLogParams) {
	go func() {
		log := &model.RequestLog{
			APIFormat:           params.APIFormat,
			Model:               params.Model,
			ResolvedModel:       params.ResolvedModel,
			PromptTokens:        params.Usage.PromptTokens,
			CompletionTokens:    params.Usage.CompletionTokens,
			UpstreamTotalTokens: params.Usage.UpstreamTotalTokens,
			Status:              "success",
		}

		if params.Entry != nil {
			log.AccountID = &params.Entry.ID
			log.AccountEmail = params.Entry.Email
		}

		if params.Err != nil {
			log.Status = "error"
			log.ErrorMessage = params.Err.Error()
		}

		if params.APIKeyID != nil {
			log.APIKeyID = params.APIKeyID
		}

		if !params.StartTime.IsZero() {
			log.LatencyMs = time.Since(params.StartTime).Milliseconds()
		}

		if storeErr := store.CreateRequestLog(log); storeErr != nil {
			slog.Error("failed to log request", "error", storeErr)
		}
	}()
}

// startSSEKeepAlive sends SSE comment lines (": keepalive\n\n") periodically
// to prevent client/proxy idle timeouts during the upstream polling phase.
// Returns a stop function; caller MUST call it before writing real SSE events.
// After stop() returns, the goroutine has fully exited and no concurrent writes remain.
func startSSEKeepAlive(w io.Writer, interval time.Duration) func() {
	stop := make(chan struct{})
	done := make(chan struct{})

	flusher, _ := w.(http.Flusher)

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
					return // client disconnected
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
	}()

	return func() {
		close(stop)
		<-done // wait for goroutine to fully exit
	}
}

// writeSSEEvents writes all SSE events to the writer, flushing periodically.
func writeSSEEvents(w io.Writer, events []string) {
	flusher, _ := w.(http.Flusher)
	for i, event := range events {
		if _, err := w.Write([]byte(event)); err != nil {
			return // client disconnected
		}
		// Flush every 10 events or on the last event for responsive streaming
		if flusher != nil && (i%10 == 9 || i == len(events)-1) {
			flusher.Flush()
		}
	}
}

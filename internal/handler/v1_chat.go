package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/proxy"
	"github.com/this2api/this2api/internal/schema"
)

func GetModels(c *gin.Context) {
	cached := proxy.ListCachedModels()
	data := make([]schema.ModelInfo, 0, len(cached))

	if len(cached) > 0 {
		for _, m := range cached {
			data = append(data, schema.ModelInfo{
				ID:      m.ID,
				Object:  "model",
				Created: 1722500000,
				OwnedBy: m.Provider,
				Tier:    m.Tier,
			})
		}
	} else {
		modelIDs := proxy.ListModels()
		for _, id := range modelIDs {
			data = append(data, schema.ModelInfo{
				ID:      id,
				Object:  "model",
				Created: 1722500000,
				OwnedBy: "thisorthis.ai",
			})
		}
	}

	c.JSON(http.StatusOK, schema.ModelListResponse{
		Object: "list",
		Data:   data,
	})
}

func ChatCompletions(c *gin.Context) {
	startTime := time.Now()

	var req schema.ChatCompletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	temperature := 0.7
	if req.Temperature != nil {
		temperature = *req.Temperature
	}
	maxTokens := 200000
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}

	models := proxy.BuildModels(req.Model, temperature, maxTokens)
	resolvedModel := proxy.ResolveModel(req.Model)
	promptText := proxy.ConvertMessagesToPrompt(req.Messages)
	promptText = proxy.PrependOutputGuidance(promptText)

	// Extract api_key_id before goroutine
	var apiKeyID *uint
	if v, exists := c.Get("api_key_id"); exists {
		if id, ok := v.(uint); ok {
			apiKeyID = &id
		}
	}

	// For streaming requests, start SSE headers and keepalive BEFORE the blocking poll
	if req.Stream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		c.Header("Connection", "keep-alive")
		c.Writer.Flush()

		// Start keepalive heartbeat (sends ": keepalive\n\n" every 15s)
		stopKeepAlive := startSSEKeepAlive(c.Writer, 15*time.Second)

		// Execute comparison with auto-continuation for long outputs
		content, entry, tokensUsed, streamTruncated, err := proxy.ExecuteWithContinuation(c.Request.Context(), promptText, models)

		// Stop keepalive before writing actual events
		stopKeepAlive()

		if err != nil {
			logRequestAsync(requestLogParams{
				APIFormat: "openai", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
				Usage: proxy.UsageStats{}, Err: err, APIKeyID: apiKeyID, StartTime: startTime,
			})
			errEvent := fmt.Sprintf("data: %s\n\ndata: [DONE]\n\n",
				mustJSON(gin.H{"error": gin.H{"message": "service temporarily unavailable", "type": "server_error"}}))
			c.Writer.Write([]byte(errEvent))
			c.Writer.Flush()
			return
		}

		usage := proxy.CalcUsage(promptText, content, tokensUsed)

		logRequestAsync(requestLogParams{
			APIFormat: "openai", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
			Usage: usage, Err: nil, APIKeyID: apiKeyID, StartTime: startTime,
		})

		events := proxy.OpenAIStreamEvents(content, req.Model, streamTruncated)
		writeSSEEvents(c.Writer, events)
		return
	}

	// Non-streaming path
	content, entry, tokensUsed, truncated, err := proxy.ExecuteWithContinuation(c.Request.Context(), promptText, models)
	if err != nil {
		logRequestAsync(requestLogParams{
			APIFormat: "openai", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
			Usage: proxy.UsageStats{}, Err: err, APIKeyID: apiKeyID, StartTime: startTime,
		})
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "service temporarily unavailable"})
		return
	}

	usage := proxy.CalcUsage(promptText, content, tokensUsed)

	logRequestAsync(requestLogParams{
		APIFormat: "openai", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
		Usage: usage, Err: nil, APIKeyID: apiKeyID, StartTime: startTime,
	})

	finishReason := "stop"
	if truncated {
		finishReason = "length"
	}

	resp := schema.ChatCompletionResponse{
		ID:      "chatcmpl-" + time.Now().Format("20060102150405"),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []schema.ChatCompletionChoice{
			{
				Index:        0,
				Message:      schema.ChatMessage{Role: "assistant", Content: content},
				FinishReason: finishReason,
			},
		},
		Usage: schema.Usage{
			PromptTokens:     usage.PromptTokens,
			CompletionTokens: usage.CompletionTokens,
			TotalTokens:      usage.PromptTokens + usage.CompletionTokens,
		},
	}
	c.JSON(http.StatusOK, resp)
}

// mustJSON marshals v to JSON string, panics on error (should never happen with gin.H).
func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

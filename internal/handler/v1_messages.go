package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/this2api/this2api/internal/proxy"
	"github.com/this2api/this2api/internal/schema"
)

func AnthropicMessages(c *gin.Context) {
	startTime := time.Now()

	var req schema.AnthropicMessagesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	temperature := 0.7
	if req.Temperature != nil {
		temperature = *req.Temperature
	}
	maxTokens := 200000
	if req.MaxTokens > 0 {
		maxTokens = req.MaxTokens
	}

	models := proxy.BuildModels(req.Model, temperature, maxTokens)
	resolvedModel := proxy.ResolveModel(req.Model)
	systemText := req.GetSystemText()
	thinkingEnabled := req.IsThinkingEnabled()

	// NOTE: tool_choice and thinking.budget_tokens are accepted but not enforced.
	var promptText string
	var triggerSignal string

	if len(req.Tools) > 0 || thinkingEnabled {
		var err error
		promptText, triggerSignal, err = proxy.ConvertAnthropicToPromptV2(
			systemText, req.Messages, req.Tools, thinkingEnabled,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
	} else {
		promptText = proxy.ConvertAnthropicToPrompt(systemText, req.Messages)
	}

	promptText = proxy.PrependOutputGuidance(promptText)

	// Extract api_key_id before goroutine
	var apiKeyID *uint
	if v, exists := c.Get("api_key_id"); exists {
		if id, ok := v.(uint); ok {
			apiKeyID = &id
		}
	}

	useV2 := len(req.Tools) > 0 || thinkingEnabled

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
				APIFormat: "anthropic", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
				Usage: proxy.UsageStats{}, Err: err, APIKeyID: apiKeyID, StartTime: startTime,
			})
			errEvent := fmt.Sprintf("event: error\ndata: %s\n\n",
				mustJSON(gin.H{"type": "error", "error": gin.H{"type": "api_error", "message": "service temporarily unavailable"}}))
			c.Writer.Write([]byte(errEvent))
			c.Writer.Flush()
			return
		}

		usage := proxy.CalcUsage(promptText, content, tokensUsed)

		logRequestAsync(requestLogParams{
			APIFormat: "anthropic", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
			Usage: usage, Err: nil, APIKeyID: apiKeyID, StartTime: startTime,
		})

		var events []string
		if useV2 {
			parsedBlocks := proxy.ParseResponseText(content, triggerSignal, thinkingEnabled)
			if len(parsedBlocks) > 0 {
				events = proxy.AnthropicStreamEventsV2(parsedBlocks, req.Model, usage.CompletionTokens, usage.PromptTokens, streamTruncated)
			} else {
				events = proxy.AnthropicStreamEvents(content, req.Model, usage.CompletionTokens, usage.PromptTokens, streamTruncated)
			}
		} else {
			events = proxy.AnthropicStreamEvents(content, req.Model, usage.CompletionTokens, usage.PromptTokens, streamTruncated)
		}

		writeSSEEvents(c.Writer, events)
		return
	}

	// Non-streaming path with auto-continuation for long outputs
	content, entry, tokensUsed, truncated, err := proxy.ExecuteWithContinuation(c.Request.Context(), promptText, models)
	if err != nil {
		logRequestAsync(requestLogParams{
			APIFormat: "anthropic", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
			Usage: proxy.UsageStats{}, Err: err, APIKeyID: apiKeyID, StartTime: startTime,
		})
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type":    "api_error",
			"message": "service temporarily unavailable",
		}})
		return
	}

	usage := proxy.CalcUsage(promptText, content, tokensUsed)

	logRequestAsync(requestLogParams{
		APIFormat: "anthropic", Model: req.Model, ResolvedModel: resolvedModel, Entry: entry,
		Usage: usage, Err: nil, APIKeyID: apiKeyID, StartTime: startTime,
	})

	// Parse response for tools/thinking if applicable
	var parsedBlocks []proxy.ParsedBlock
	if useV2 {
		parsedBlocks = proxy.ParseResponseText(content, triggerSignal, thinkingEnabled)
	}

	msgID := "msg_" + uuid.New().String()[:24]

	// Determine stop_reason based on truncation and tool use
	stopReason := "end_turn"
	if truncated {
		stopReason = "max_tokens"
	}

	if useV2 && len(parsedBlocks) > 0 {
		var contentBlocks []schema.ContentBlock
		hasToolCall := false

		for _, block := range parsedBlocks {
			switch block.Type {
			case "text":
				contentBlocks = append(contentBlocks, schema.ContentBlock{
					Type: "text",
					Text: block.Text,
				})
			case "thinking":
				contentBlocks = append(contentBlocks, schema.ContentBlock{
					Type:     "thinking",
					Thinking: block.Thinking,
				})
			case "tool_call":
				hasToolCall = true
				inputJSON, _ := json.Marshal(block.ToolArgs)
				toolID, err := proxy.GenerateToolID()
				if err != nil {
					toolID = "toolu_" + uuid.New().String()[:12]
				}
				contentBlocks = append(contentBlocks, schema.ContentBlock{
					Type:  "tool_use",
					ID:    toolID,
					Name:  block.ToolName,
					Input: inputJSON,
				})
			}
		}

		if hasToolCall {
			stopReason = "tool_use"
		}

		resp := schema.AnthropicMessagesResponse{
			ID:         msgID,
			Type:       "message",
			Role:       "assistant",
			Content:    contentBlocks,
			Model:      req.Model,
			StopReason: stopReason,
			Usage: schema.AnthropicUsage{
				InputTokens:  usage.PromptTokens,
				OutputTokens: usage.CompletionTokens,
			},
		}
		c.JSON(http.StatusOK, resp)
		return
	}

	resp := schema.AnthropicMessagesResponse{
		ID:   msgID,
		Type: "message",
		Role: "assistant",
		Content: []schema.ContentBlock{
			{Type: "text", Text: content},
		},
		Model:      req.Model,
		StopReason: stopReason,
		Usage: schema.AnthropicUsage{
			InputTokens:  usage.PromptTokens,
			OutputTokens: usage.CompletionTokens,
		},
	}
	c.JSON(http.StatusOK, resp)
}

package schema

import "encoding/json"

// Anthropic compatible request/response types

type AnthropicMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"` // string or []ContentBlock
}

func (m *AnthropicMessage) GetTextContent() string {
	// Try as plain string
	var s string
	if err := json.Unmarshal(m.Content, &s); err == nil {
		return s
	}
	// Try as content block array
	var blocks []ContentBlock
	if err := json.Unmarshal(m.Content, &blocks); err == nil {
		var text string
		for _, b := range blocks {
			if b.Type == "text" {
				text += b.Text
			}
		}
		return text
	}
	return string(m.Content)
}

// ContentBlock supports text, thinking, tool_use, and tool_result types.
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// thinking
	Thinking string `json:"thinking,omitempty"`
	// tool_use
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
	// tool_result
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

// ToolDefinition represents an Anthropic tool definition.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// ToolChoice represents the tool choice configuration.
type ToolChoice struct {
	Type string `json:"type"` // "auto", "any", "tool"
	Name string `json:"name,omitempty"`
}

// ThinkingConfig represents the thinking configuration.
type ThinkingConfig struct {
	Type         string `json:"type"` // "enabled" / "disabled"
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

type AnthropicMessagesRequest struct {
	Model         string             `json:"model" binding:"required"`
	Messages      []AnthropicMessage `json:"messages" binding:"required"`
	MaxTokens     int                `json:"max_tokens,omitempty"`
	System        json.RawMessage    `json:"system,omitempty"` // string or []ContentBlock
	Temperature   *float64           `json:"temperature,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	TopP          *float64           `json:"top_p,omitempty"`
	TopK          *int               `json:"top_k,omitempty"`
	Tools         []ToolDefinition   `json:"tools,omitempty"`
	ToolChoice    *ToolChoice        `json:"tool_choice,omitempty"`
	Thinking      *ThinkingConfig    `json:"thinking,omitempty"`
}

func (r *AnthropicMessagesRequest) GetSystemText() string {
	if r.System == nil {
		return ""
	}
	// Try as string
	var s string
	if err := json.Unmarshal(r.System, &s); err == nil {
		return s
	}
	// Try as content block array
	var blocks []ContentBlock
	if err := json.Unmarshal(r.System, &blocks); err == nil {
		var text string
		for _, b := range blocks {
			if b.Type == "text" {
				text += b.Text
			}
		}
		return text
	}
	return ""
}

// IsThinkingEnabled returns true if thinking is configured as enabled.
func (r *AnthropicMessagesRequest) IsThinkingEnabled() bool {
	return r.Thinking != nil && r.Thinking.Type == "enabled"
}

type AnthropicMessagesResponse struct {
	ID           string         `json:"id"`
	Type         string         `json:"type"`
	Role         string         `json:"role"`
	Content      []ContentBlock `json:"content"`
	Model        string         `json:"model"`
	StopReason   string         `json:"stop_reason"`
	StopSequence *string        `json:"stop_sequence"`
	Usage        AnthropicUsage `json:"usage"`
}

type AnthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

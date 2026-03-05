package model

import "time"

type RequestLog struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`

	APIKeyID   *uint  `json:"api_key_id"`
	APIFormat     string `json:"api_format"` // openai | anthropic
	Model         string `json:"model"`
	ResolvedModel string `json:"resolved_model"` // actual upstream model after alias mapping
	PromptTokens        int `gorm:"default:0" json:"prompt_tokens"`
	CompletionTokens    int `gorm:"default:0" json:"completion_tokens"`
	UpstreamTotalTokens int `gorm:"default:0" json:"upstream_total_tokens"` // raw tokens_used from upstream

	AccountID    *uint  `json:"account_id"`
	AccountEmail string `json:"account_email"`

	Status       string `json:"status"` // success | error
	ErrorMessage string `json:"error_message"`
	LatencyMs    int64  `json:"latency_ms"`
}

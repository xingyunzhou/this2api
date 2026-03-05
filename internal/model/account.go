package model

import "time"

type Account struct {
	BaseModel
	Email       string `gorm:"uniqueIndex;not null" json:"email"`
	Password    string `gorm:"not null" json:"-"`
	GivenName   string `json:"given_name"`
	FamilyName  string `json:"family_name"`

	// Tokens (hidden from JSON by default)
	IDToken      string `json:"-"`
	AccessToken  string `json:"-"`
	RefreshToken string `json:"-"`

	// Status
	Status       string `gorm:"default:active" json:"status"` // active | disabled | error
	ErrorMessage string `json:"error_message"`

	// Quota (updated by scheduler)
	Plan            string   `gorm:"default:free" json:"plan"` // free | pro | ultimate
	QuotaUsed       float64  `json:"quota_used"`
	QuotaRemaining  float64  `gorm:"default:100" json:"quota_remaining"`
	QuotaUpdatedAt  *time.Time `json:"quota_updated_at"`

	// Stats
	TotalRequests   int64  `gorm:"default:0" json:"total_requests"`
	TotalTokensUsed int64  `gorm:"default:0" json:"total_tokens_used"`
	FailCount       int    `gorm:"default:0" json:"fail_count"`
	CooldownUntil   *time.Time `json:"cooldown_until"`

	// Original registration time
	RegisteredAt *time.Time `json:"registered_at"`
}

package model

import "time"

type APIKey struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`

	Name         string `gorm:"not null" json:"name"`
	KeyHash      string `gorm:"uniqueIndex;not null" json:"-"`
	KeyPrefix    string `gorm:"not null" json:"key_prefix"` // "sk-xxxx..."
	KeyEncrypted string `json:"-"`                           // AES-encrypted full key
	IsActive     bool   `gorm:"default:true" json:"is_active"`

	// Limits
	RateLimit int `gorm:"default:60" json:"rate_limit"` // requests per minute

	// Stats
	TotalRequests int64      `gorm:"default:0" json:"total_requests"`
	LastUsedAt    *time.Time `json:"last_used_at"`
}

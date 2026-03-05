package model

import "time"

// ModelAlias stores a mapping from request model name to upstream model name.
type ModelAlias struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FromModel string    `gorm:"uniqueIndex;not null" json:"from_model"` // downstream request name
	ToModel   string    `gorm:"not null" json:"to_model"`               // upstream actual name
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

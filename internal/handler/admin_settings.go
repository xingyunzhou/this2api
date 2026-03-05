package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/schema"
	"github.com/this2api/this2api/internal/store"
)

func GetSettings(c *gin.Context) {
	schedulingMode, _ := config.PoolSchedulingMode.Load().(string)
	if schedulingMode == "" {
		schedulingMode = "deplete_first"
	}
	c.JSON(http.StatusOK, schema.SettingsResponse{
		MaxFailCount:         config.C.Pool.MaxFailCount,
		CooldownSeconds:      config.C.Pool.CooldownSeconds,
		QuotaCheckInterval:   config.C.Pool.QuotaCheckInterval,
		TokenRefreshInterval: "2m (auto-batch)",
		LogRetentionDays:     int(config.LogRetentionDays.Load()),
		SchedulingMode:       schedulingMode,
		AntiTruncation:       config.AntiTruncation.Load(),
	})
}

func UpdateSchedulingMode(c *gin.Context) {
	var req struct {
		SchedulingMode string `json:"scheduling_mode" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	if req.SchedulingMode != "round_robin" && req.SchedulingMode != "deplete_first" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scheduling_mode must be round_robin or deplete_first"})
		return
	}

	config.PoolSchedulingMode.Store(req.SchedulingMode)
	slog.Info("scheduling mode updated", "mode", req.SchedulingMode)
	c.JSON(http.StatusOK, gin.H{"message": "scheduling mode updated", "scheduling_mode": req.SchedulingMode})
}

func UpdateAntiTruncation(c *gin.Context) {
	var req struct {
		AntiTruncation *bool `json:"anti_truncation"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.AntiTruncation == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "anti_truncation field is required"})
		return
	}

	config.AntiTruncation.Store(*req.AntiTruncation)
	slog.Info("anti-truncation mode updated", "enabled", *req.AntiTruncation)
	c.JSON(http.StatusOK, gin.H{"message": "anti-truncation mode updated", "anti_truncation": *req.AntiTruncation})
}

func UpdatePassword(c *gin.Context) {
	userID, _ := c.Get("user_id")
	var uid uint
	switch v := userID.(type) {
	case float64:
		uid = uint(v)
	case uint:
		uid = v
	}

	var req schema.UpdatePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	// Verify old password
	admin, err := store.GetAdminByUsername("admin")
	if err != nil {
		slog.Error("failed to get admin", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	if !store.VerifyAdminPassword(admin, req.OldPassword) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "old password is incorrect"})
		return
	}

	if err := store.UpdateAdminPassword(uid, req.NewPassword); err != nil {
		slog.Error("failed to update password", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update password"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}

func UpdateLogRetention(c *gin.Context) {
	var req struct {
		RetentionDays int `json:"retention_days" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	if req.RetentionDays < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "retention_days must be at least 1"})
		return
	}

	config.LogRetentionDays.Store(int32(req.RetentionDays))
	slog.Info("log retention updated", "days", req.RetentionDays)
	c.JSON(http.StatusOK, gin.H{"message": "log retention updated", "retention_days": req.RetentionDays})
}

func CleanupLogs(c *gin.Context) {
	days := int(config.LogRetentionDays.Load())
	if days <= 0 {
		days = 30
	}

	deleted, err := store.CleanupOldLogs(days)
	if err != nil {
		slog.Error("failed to cleanup logs", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to cleanup logs"})
		return
	}

	slog.Info("logs cleaned up", "deleted", deleted, "retention_days", days)
	c.JSON(http.StatusOK, gin.H{"message": "logs cleaned up", "deleted": deleted})
}

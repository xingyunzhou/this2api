package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/store"
)

func GetAPIKeys(c *gin.Context) {
	keys, err := store.GetAllAPIKeys()
	if err != nil {
		slog.Error("failed to get API keys", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load API keys"})
		return
	}
	c.JSON(http.StatusOK, keys)
}

func CreateAPIKey(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	apiKey, plainKey, err := store.CreateAPIKey(req.Name)
	if err != nil {
		slog.Error("failed to create API key", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create API key"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":         apiKey.ID,
		"name":       apiKey.Name,
		"key_prefix": apiKey.KeyPrefix,
		"key":        plainKey,
	})
}

func DeleteAPIKey(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid API key ID"})
		return
	}

	if err := store.DeleteAPIKey(uint(id)); err != nil {
		slog.Error("failed to delete API key", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete API key"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

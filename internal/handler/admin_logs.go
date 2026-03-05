package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/schema"
	"github.com/this2api/this2api/internal/store"
)

func GetLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "50"))
	model := c.Query("model")
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}

	logs, total, err := store.GetRequestLogs(page, pageSize, model, status)
	if err != nil {
		slog.Error("failed to get logs", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load logs"})
		return
	}

	c.JSON(http.StatusOK, schema.PaginatedResponse{
		Data:  logs,
		Total: total,
		Page:  page,
		Size:  pageSize,
	})
}

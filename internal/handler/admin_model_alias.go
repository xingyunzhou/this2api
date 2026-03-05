package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/proxy"
	"github.com/this2api/this2api/internal/store"
)

// GetModelAliases returns all model aliases.
func GetModelAliases(c *gin.Context) {
	aliases, err := store.GetModelAliases()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load aliases"})
		return
	}
	c.JSON(http.StatusOK, aliases)
}

// CreateModelAliasRequest is the request body for creating a model alias.
type CreateModelAliasRequest struct {
	FromModel string `json:"from_model" binding:"required"`
	ToModel   string `json:"to_model" binding:"required"`
}

// CreateModelAlias creates a new model alias.
func CreateModelAlias(c *gin.Context) {
	var req CreateModelAliasRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	alias, err := store.CreateModelAlias(req.FromModel, req.ToModel)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			c.JSON(http.StatusConflict, gin.H{"error": "alias for this model already exists"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create alias"})
		}
		return
	}

	reloadUserAliases()
	c.JSON(http.StatusOK, alias)
}

// UpdateModelAlias updates an existing model alias.
func UpdateModelAlias(c *gin.Context) {
	idUint, err := parseIDParam(c)
	if err != nil {
		return // response already sent
	}

	var req CreateModelAliasRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	rows, err := store.UpdateModelAlias(idUint, req.FromModel, req.ToModel)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update alias"})
		return
	}
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "alias not found"})
		return
	}

	reloadUserAliases()
	c.JSON(http.StatusOK, gin.H{"message": "updated"})
}

// DeleteModelAlias deletes a model alias.
func DeleteModelAlias(c *gin.Context) {
	idUint, err := parseIDParam(c)
	if err != nil {
		return // response already sent
	}

	rows, err := store.DeleteModelAlias(idUint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete alias"})
		return
	}
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "alias not found"})
		return
	}

	reloadUserAliases()
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// parseIDParam extracts and validates the :id path parameter.
func parseIDParam(c *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, err
	}
	return uint(id), nil
}

// reloadUserAliases reloads user-defined aliases from DB into memory.
func reloadUserAliases() {
	aliasMap, err := store.GetModelAliasMap()
	if err != nil {
		slog.Warn("failed to reload user aliases", "error", err)
		return
	}
	proxy.LoadUserAliases(aliasMap)
}

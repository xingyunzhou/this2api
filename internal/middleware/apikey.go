package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/store"
)

func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := ""

		// Check Authorization: Bearer sk-xxx
		auth := c.GetHeader("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			key = strings.TrimPrefix(auth, "Bearer ")
		}

		// Also check x-api-key
		if key == "" {
			key = c.GetHeader("x-api-key")
		}

		if key == "" || len(key) < 10 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid API key"})
			c.Abort()
			return
		}

		hash := store.HashAPIKey(key)
		apiKey, err := store.GetAPIKeyByHash(hash)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid API key"})
			c.Abort()
			return
		}

		_ = store.UpdateAPIKeyUsage(apiKey.ID)

		c.Set("api_key_id", apiKey.ID)
		c.Next()
	}
}

package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/model"
	"github.com/this2api/this2api/internal/pool"
	"github.com/this2api/this2api/internal/schema"
	"github.com/this2api/this2api/internal/store"
)

func GetAccounts(c *gin.Context) {
	accounts, err := store.GetAllAccounts()
	if err != nil {
		slog.Error("failed to get accounts", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load accounts"})
		return
	}
	c.JSON(http.StatusOK, accounts)
}

func CreateAccount(c *gin.Context) {
	var req struct {
		Email      string `json:"email" binding:"required"`
		Password   string `json:"password" binding:"required"`
		GivenName  string `json:"given_name"`
		FamilyName string `json:"family_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password are required"})
		return
	}

	account := &model.Account{
		Email:      req.Email,
		Password:   req.Password,
		GivenName:  req.GivenName,
		FamilyName: req.FamilyName,
		Status:     "active",
	}
	if err := store.CreateAccount(account); err != nil {
		slog.Error("failed to create account", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create account"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusCreated, account)
}

func ImportAccounts(c *gin.Context) {
	var items []schema.AccountImportItem
	if err := c.ShouldBindJSON(&items); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON format"})
		return
	}

	accounts := make([]model.Account, 0, len(items))
	for _, item := range items {
		acc := model.Account{
			Email:        item.Email,
			Password:     item.Password,
			GivenName:    item.GivenName,
			FamilyName:   item.FamilyName,
			IDToken:      item.IDToken,
			AccessToken:  item.AccessToken,
			RefreshToken: item.RefreshToken,
			Status:       "active",
		}
		if item.RegisteredAt != "" {
			t, err := time.Parse(time.RFC3339, item.RegisteredAt)
			if err == nil {
				acc.RegisteredAt = &t
			}
		}
		accounts = append(accounts, acc)
	}

	created, err := store.BatchCreateAccounts(accounts)
	if err != nil {
		slog.Error("failed to import accounts", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to import accounts"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, gin.H{
		"message":    "import completed",
		"total":      len(items),
		"created":    created,
		"duplicates": len(items) - created,
	})
}

func ExportAccounts(c *gin.Context) {
	accounts, err := store.GetAllAccounts()
	if err != nil {
		slog.Error("failed to export accounts", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export accounts"})
		return
	}

	items := make([]schema.AccountImportItem, 0, len(accounts))
	for _, acc := range accounts {
		item := schema.AccountImportItem{
			Email:        acc.Email,
			Password:     acc.Password,
			GivenName:    acc.GivenName,
			FamilyName:   acc.FamilyName,
			IDToken:      acc.IDToken,
			AccessToken:  acc.AccessToken,
			RefreshToken: acc.RefreshToken,
		}
		if acc.RegisteredAt != nil {
			item.RegisteredAt = acc.RegisteredAt.Format(time.RFC3339)
		}
		items = append(items, item)
	}

	c.Header("Content-Disposition", "attachment; filename=accounts.json")
	c.JSON(http.StatusOK, items)
}

func UpdateAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	var req struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		GivenName  string `json:"given_name"`
		FamilyName string `json:"family_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	account, err := store.GetAccountByID(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
		return
	}

	if req.Email != "" {
		account.Email = req.Email
	}
	if req.Password != "" {
		account.Password = req.Password
	}
	account.GivenName = req.GivenName
	account.FamilyName = req.FamilyName

	if err := store.UpdateAccount(account); err != nil {
		slog.Error("failed to update account", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update account"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, account)
}

func DeleteAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	if err := store.DeleteAccount(uint(id)); err != nil {
		slog.Error("failed to delete account", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete account"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

func EnableAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	if err := store.UpdateAccountStatus(uint(id), "active", ""); err != nil {
		slog.Error("failed to enable account", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enable account"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, gin.H{"message": "enabled"})
}

func DisableAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	if err := store.UpdateAccountStatus(uint(id), "disabled", ""); err != nil {
		slog.Error("failed to disable account", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to disable account"})
		return
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, gin.H{"message": "disabled"})
}

func RefreshAccountQuota(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	account, err := store.GetAccountByID(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
		return
	}

	// Use pool to refresh token and fetch quota
	entry := &pool.AccountEntry{
		ID:           account.ID,
		Email:        account.Email,
		Password:     account.Password,
		RefreshToken: account.RefreshToken,
	}

	// Login to get fresh token
	result, err := pool.RefreshAccount(entry)
	if err != nil {
		// Try full login
		result, err = pool.Login(account.Email, account.Password)
		if err != nil {
			slog.Error("failed to login for quota refresh", "email", account.Email, "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to authenticate account"})
			return
		}
	}

	// Fetch billing/quota from ThisOrThis API
	quota, err := pool.FetchQuota(result.IDToken)
	if err != nil {
		slog.Error("failed to fetch quota", "email", account.Email, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch quota"})
		return
	}

	_ = store.UpdateAccountQuota(account.ID, quota.Plan, quota.Used, quota.Remaining)
	pool.Global.Reload()

	c.JSON(http.StatusOK, gin.H{
		"message":         "refreshed",
		"plan":            quota.Plan,
		"quota_used":      quota.Used,
		"quota_remaining": quota.Remaining,
	})
}

func BatchAccountAction(c *gin.Context) {
	var req schema.BatchActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if req.Action != "enable" && req.Action != "disable" && req.Action != "delete" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid action, must be one of: enable, disable, delete"})
		return
	}

	for _, id := range req.IDs {
		switch req.Action {
		case "enable":
			_ = store.UpdateAccountStatus(id, "active", "")
		case "disable":
			_ = store.UpdateAccountStatus(id, "disabled", "")
		case "delete":
			_ = store.DeleteAccount(id)
		}
	}

	pool.Global.Reload()
	c.JSON(http.StatusOK, gin.H{"message": "batch action completed", "action": req.Action, "count": len(req.IDs)})
}

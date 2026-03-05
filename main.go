package main

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/handler"
	"github.com/this2api/this2api/internal/middleware"
	"github.com/this2api/this2api/internal/pool"
	"github.com/this2api/this2api/internal/proxy"
	"github.com/this2api/this2api/internal/store"
)

func main() {
	// Load config
	config.Load()

	// Auto-detect API base URL from upstream frontend
	proxy.AutoDetectAndUpdate()

	// Initialize HTTP client with configured timeout
	proxy.InitHTTPClient()

	// Warn about default credentials
	if config.C.Auth.SecretKey == "this2api-default-secret-change-me" {
		slog.Warn("WARNING: using default JWT secret key! Set THIS2API_AUTH_SECRET_KEY for production use")
	}
	if config.C.Auth.AdminPassword == "admin" {
		slog.Warn("WARNING: using default admin password! Set THIS2API_AUTH_ADMIN_PASSWORD for production use")
	}

	// Init database
	store.Init()

	// Ensure default admin
	store.EnsureDefaultAdmin(config.C.Auth.AdminPassword)

	// Load account pool
	pool.Global.Reload()

	// Load user-defined model aliases from DB
	if aliasMap, err := store.GetModelAliasMap(); err == nil {
		proxy.LoadUserAliases(aliasMap)
		slog.Info("user model aliases loaded", "count", len(aliasMap))
	}

	// Set token provider for lazy model refresh (avoids circular import)
	proxy.SetTokenProvider(func() string {
		if entry := pool.Global.GetToken(); entry != nil {
			return entry.IDToken
		}
		return ""
	})

	// Fetch dynamic model list from upstream (needs a valid token)
	if entry := pool.Global.GetToken(); entry != nil {
		if err := proxy.FetchUpstreamModels(entry.IDToken); err != nil {
			slog.Warn("failed to fetch upstream models", "error", err)
		}
	}

	// Setup Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Trust only loopback and private network proxies for correct ClientIP()
	_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"})
	r.Use(middleware.CORS())
	r.Use(middleware.Logger())
	r.Use(gin.Recovery())

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status": "healthy",
			"pool":   gin.H{"total": pool.Global.Size(), "available": pool.Global.Available()},
		})
	})

	// API proxy routes (with API key auth)
	v1 := r.Group("/v1")
	v1.Use(middleware.APIKeyAuth())
	{
		v1.GET("/models", handler.GetModels)
		v1.POST("/chat/completions", handler.ChatCompletions)
		v1.POST("/messages", handler.AnthropicMessages)
	}

	// Admin API routes (with JWT auth)
	admin := r.Group("/admin/api")
	admin.POST("/login", handler.AdminLogin)

	adminAuth := admin.Group("")
	adminAuth.Use(middleware.JWTAuth())
	{
		adminAuth.GET("/dashboard", handler.GetDashboard)

		// Accounts
		adminAuth.GET("/accounts", handler.GetAccounts)
		adminAuth.POST("/accounts", handler.CreateAccount)
		adminAuth.POST("/accounts/import", handler.ImportAccounts)
		adminAuth.GET("/accounts/export", handler.ExportAccounts)
		adminAuth.PUT("/accounts/:id", handler.UpdateAccount)
		adminAuth.DELETE("/accounts/:id", handler.DeleteAccount)
		adminAuth.POST("/accounts/:id/enable", handler.EnableAccount)
		adminAuth.POST("/accounts/:id/disable", handler.DisableAccount)
		adminAuth.POST("/accounts/:id/refresh", handler.RefreshAccountQuota)
		adminAuth.POST("/accounts/batch", handler.BatchAccountAction)
		adminAuth.POST("/accounts/refresh-all", func(c *gin.Context) {
			go pool.RefreshAllQuotas()
			c.JSON(200, gin.H{"message": "quota refresh started"})
		})

		// API Keys
		adminAuth.GET("/apikeys", handler.GetAPIKeys)
		adminAuth.POST("/apikeys", handler.CreateAPIKey)
		adminAuth.DELETE("/apikeys/:id", handler.DeleteAPIKey)

		// Models (admin-facing, same data as /v1/models but with JWT auth)
		adminAuth.GET("/models", handler.GetModels)

		// Logs
		adminAuth.GET("/logs", handler.GetLogs)

		// Settings
		adminAuth.GET("/settings", handler.GetSettings)
		adminAuth.POST("/settings/password", handler.UpdatePassword)
		adminAuth.POST("/settings/log-retention", handler.UpdateLogRetention)
		adminAuth.POST("/settings/cleanup-logs", handler.CleanupLogs)
		adminAuth.POST("/settings/scheduling-mode", handler.UpdateSchedulingMode)
		adminAuth.POST("/settings/anti-truncation", handler.UpdateAntiTruncation)

		// Model Aliases
		adminAuth.GET("/model-aliases", handler.GetModelAliases)
		adminAuth.POST("/model-aliases", handler.CreateModelAlias)
		adminAuth.PUT("/model-aliases/:id", handler.UpdateModelAlias)
		adminAuth.DELETE("/model-aliases/:id", handler.DeleteModelAlias)
	}

	// Serve frontend (embedded or from disk)
	serveFrontend(r)

	// Start scheduled background tasks
	startScheduler()

	// Start
	addr := fmt.Sprintf("%s:%d", config.C.Server.Host, config.C.Server.Port)
	slog.Info("this2api starting",
		"addr", addr,
		"accounts", pool.Global.Size(),
		"available", pool.Global.Available(),
	)

	fmt.Println("┌─────────────────────────────────────────┐")
	fmt.Println("│           this2api - Go Edition          │")
	fmt.Println("├─────────────────────────────────────────┤")
	fmt.Printf("│  Server:    http://%s\n", addr)
	fmt.Printf("│  Admin:     http://%s/\n", addr)
	fmt.Printf("│  API Docs:  http://%s/health\n", addr)
	fmt.Println("│                                         │")
	fmt.Println("│  Endpoints:                             │")
	fmt.Println("│    POST /v1/chat/completions  (OpenAI)  │")
	fmt.Println("│    POST /v1/messages       (Anthropic)  │")
	fmt.Println("│    GET  /v1/models                      │")
	fmt.Println("└─────────────────────────────────────────┘")

	if err := r.Run(addr); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func serveFrontend(r *gin.Engine) {
	// Try to serve from web/dist directory if it exists (development)
	if info, err := os.Stat("web/dist"); err == nil && info.IsDir() {
		slog.Info("serving frontend from web/dist (development mode)")
		r.Static("/assets", "web/dist/assets")
		r.StaticFile("/favicon.ico", "web/dist/favicon.ico")
		r.NoRoute(func(c *gin.Context) {
			c.File("web/dist/index.html")
		})
		return
	}

	// Try embedded filesystem
	if embeddedFS != nil {
		slog.Info("serving frontend from embedded filesystem")
		distFS, err := fs.Sub(embeddedFS, "web/dist")
		if err != nil {
			slog.Warn("embedded frontend not available", "error", err)
			noFrontendFallback(r)
			return
		}
		// Pre-read index.html for SPA fallback.
		// Using c.FileFromFS("index.html", ...) would trigger http.FileServer's
		// built-in "/index.html" → "./" redirect, causing an infinite redirect loop.
		indexHTML, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			slog.Warn("index.html not found in embedded filesystem", "error", err)
			noFrontendFallback(r)
			return
		}
		fileServer := http.FileServer(http.FS(distFS))
		r.NoRoute(func(c *gin.Context) {
			// Try to serve static file (skip root — it's a directory, not a file)
			path := c.Request.URL.Path
			if path != "/" {
				f, err := distFS.Open(path[1:]) // strip leading /
				if err == nil {
					f.Close()
					fileServer.ServeHTTP(c.Writer, c.Request)
					return
				}
			}
			// Root path or SPA fallback: serve pre-read index.html directly
			c.Data(200, "text/html; charset=utf-8", indexHTML)
		})
		return
	}

	noFrontendFallback(r)
}

// embeddedFS will be set by embed.go when frontend is built
var embeddedFS fs.FS

func noFrontendFallback(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"service":   "this2api",
			"version":   "1.0.0",
			"accounts":  fmt.Sprintf("%d/%d available", pool.Global.Available(), pool.Global.Size()),
			"admin":     "Frontend not built. Run 'cd web && npm run build' first.",
			"endpoints": gin.H{
				"POST /v1/chat/completions": "OpenAI compatible",
				"POST /v1/messages":         "Anthropic compatible",
				"GET  /v1/models":           "List models",
				"POST /admin/api/login":     "Admin login",
			},
		})
	})
}

func startScheduler() {
	quotaInterval, err := time.ParseDuration(config.C.Pool.QuotaCheckInterval)
	if err != nil || quotaInterval <= 0 {
		quotaInterval = 30 * time.Minute
	}

	// Quota check ticker
	go func() {
		ticker := time.NewTicker(quotaInterval)
		defer ticker.Stop()
		for range ticker.C {
			slog.Info("scheduled quota check starting")
			pool.RefreshAllQuotas()
		}
	}()

	// Token refresh ticker — rolling batch every 2 minutes
	// IDToken expires in 1 hour, so we must cycle all accounts within that window.
	// Batch size = ceil(total_accounts / 30), since 60min / 2min = 30 ticks per hour.
	tokenBatchInterval := 2 * time.Minute
	go func() {
		ticker := time.NewTicker(tokenBatchInterval)
		defer ticker.Stop()
		for range ticker.C {
			ticksPerHour := 30 // 60min / 2min
			total := pool.Global.Size()
			batchSize := (total + ticksPerHour - 1) / ticksPerHour // ceil division
			if batchSize < 5 {
				batchSize = 5
			}
			pool.RefreshTokensBatch(batchSize)
		}
	}()

	// Log cleanup ticker (every 24 hours)
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			days := int(config.LogRetentionDays.Load())
			if days <= 0 {
				continue
			}
			slog.Info("scheduled log cleanup starting", "retention_days", days)
			deleted, err := store.CleanupOldLogs(days)
			if err != nil {
				slog.Error("log cleanup failed", "error", err)
			} else if deleted > 0 {
				slog.Info("log cleanup completed", "deleted", deleted)
			}
		}
	}()

	// Model list refresh (every 6 hours)
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if entry := pool.Global.GetToken(); entry != nil {
				if err := proxy.FetchUpstreamModels(entry.IDToken); err != nil {
					slog.Warn("scheduled model refresh failed", "error", err)
				}
			}
		}
	}()

	slog.Info("scheduler started",
		"quota_check_interval", quotaInterval,
		"token_batch_interval", tokenBatchInterval,
		"accounts", pool.Global.Size(),
		"log_retention_days", config.LogRetentionDays.Load(),
	)
}

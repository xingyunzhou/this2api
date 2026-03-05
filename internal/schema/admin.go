package schema

// Admin API request/response types

type LoginRequest struct {
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
	RememberMe bool   `json:"remember_me"`
}

type LoginResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

type DashboardResponse struct {
	TotalAccounts      int64            `json:"total_accounts"`
	ActiveAccounts     int64            `json:"active_accounts"`
	DisabledAccounts   int64            `json:"disabled_accounts"`
	ErrorAccounts      int64            `json:"error_accounts"`
	ExhaustedAccounts  int64            `json:"exhausted_accounts"`
	TodayRequests      int64            `json:"today_requests"`
	SuccessRate        float64          `json:"success_rate"`
	ModelDistribution  map[string]int64 `json:"model_distribution"`
	TodayTotalTokens   int64            `json:"today_total_tokens"`
	TodayAvgLatency    float64          `json:"today_avg_latency"`
	StatusDistribution map[string]int64 `json:"status_distribution"`
	QuotaOverview      QuotaOverviewData   `json:"quota_overview"`
	RecentAccounts     []RecentAccountData `json:"recent_accounts"`
}

type QuotaOverviewData struct {
	AvgUsed       float64 `json:"avg_used"`
	AvgRemaining  float64 `json:"avg_remaining"`
	TotalAccounts int64   `json:"total_accounts"`
}

type RecentAccountData struct {
	ID             uint    `json:"id"`
	Email          string  `json:"email"`
	Status         string  `json:"status"`
	Plan           string  `json:"plan"`
	QuotaRemaining float64 `json:"quota_remaining"`
	TotalRequests  int64   `json:"total_requests"`
	TotalTokensUsed int64  `json:"total_tokens_used"`
	LastUsed       string  `json:"last_used"`
	RecentRequests int64   `json:"recent_requests"`
}

type AccountImportItem struct {
	Email        string  `json:"email"`
	Password     string  `json:"password"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	IDToken      string  `json:"id_token"`
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	RegisteredAt string  `json:"registered_at"`
}

type BatchActionRequest struct {
	IDs    []uint `json:"ids" binding:"required"`
	Action string `json:"action" binding:"required"` // enable | disable | delete
}

type PaginatedResponse struct {
	Data  interface{} `json:"data"`
	Total int64       `json:"total"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
}

type SettingsResponse struct {
	MaxFailCount         int    `json:"max_fail_count"`
	CooldownSeconds      int    `json:"cooldown_seconds"`
	QuotaCheckInterval   string `json:"quota_check_interval"`
	TokenRefreshInterval string `json:"token_refresh_interval"`
	LogRetentionDays     int    `json:"log_retention_days"`
	SchedulingMode       string `json:"scheduling_mode"`
	AntiTruncation       bool   `json:"anti_truncation"`
}

type UpdatePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

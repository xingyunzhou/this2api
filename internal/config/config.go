package config

import (
	"log/slog"
	"strings"
	"sync/atomic"

	"github.com/spf13/viper"
)

type Config struct {
	Server     ServerConfig     `mapstructure:"server"`
	Auth       AuthConfig       `mapstructure:"auth"`
	Database   DatabaseConfig   `mapstructure:"database"`
	ThisOrThis ThisOrThisConfig `mapstructure:"thisorthis"`
	Pool       PoolConfig       `mapstructure:"pool"`
	Log        LogConfig        `mapstructure:"log"`
}

type LogConfig struct {
	RetentionDays int `mapstructure:"retention_days"`
}

// LogRetentionDays is an atomic int for concurrent access from HTTP handler and scheduler.
var LogRetentionDays atomic.Int32

type ServerConfig struct {
	Host string `mapstructure:"host"`
	Port int    `mapstructure:"port"`
}

type AuthConfig struct {
	SecretKey     string `mapstructure:"secret_key"`
	AdminPassword string `mapstructure:"admin_password"`
}

type DatabaseConfig struct {
	Path string `mapstructure:"path"`
}

type ThisOrThisConfig struct {
	APIBase                  string `mapstructure:"api_base"`
	CognitoPoolID            string `mapstructure:"cognito_pool_id"`
	CognitoClientID          string `mapstructure:"cognito_client_id"`
	CognitoRegion            string `mapstructure:"cognito_region"`
	AutoDetect               bool   `mapstructure:"auto_detect"`
	PollMaxRetries           int    `mapstructure:"poll_max_retries"`
	PollIntervalSecs         int    `mapstructure:"poll_interval_secs"`
	HTTPTimeoutSecs          int    `mapstructure:"http_timeout_secs"`
	ContinuationThreshold    int    `mapstructure:"continuation_threshold"`
	MaxContinuations         int    `mapstructure:"max_continuations"`
	ContinuationTimeoutSecs  int    `mapstructure:"continuation_timeout_secs"`
	AntiTruncation           bool   `mapstructure:"anti_truncation"`
}

type PoolConfig struct {
	MaxFailCount         int    `mapstructure:"max_fail_count"`
	CooldownSeconds      int    `mapstructure:"cooldown_seconds"`
	QuotaCheckInterval   string `mapstructure:"quota_check_interval"`
	TokenRefreshInterval string `mapstructure:"token_refresh_interval"`
	SchedulingMode       string `mapstructure:"scheduling_mode"`
}

// PoolSchedulingMode is an atomic string for concurrent access.
// Valid values: "round_robin", "deplete_first"
var PoolSchedulingMode atomic.Value

// AntiTruncation controls whether auto-continuation (防截断模式) is enabled.
// When enabled, long outputs are automatically continued across multiple requests.
var AntiTruncation atomic.Bool

var C Config

func Load() {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./data")

	// defaults
	viper.SetDefault("server.host", "0.0.0.0")
	viper.SetDefault("server.port", 8000)
	viper.SetDefault("auth.secret_key", "this2api-default-secret-change-me")
	viper.SetDefault("auth.admin_password", "admin")
	viper.SetDefault("database.path", "data/this2api.db")
	viper.SetDefault("thisorthis.api_base", "https://8zfv9zcp4l.execute-api.us-east-1.amazonaws.com/prod-v2")
	viper.SetDefault("thisorthis.cognito_pool_id", "us-east-1_mlWdLBCf2")
	viper.SetDefault("thisorthis.cognito_client_id", "iaq2a4mim5ksrltc5p4sa75f4")
	viper.SetDefault("thisorthis.cognito_region", "us-east-1")
	viper.SetDefault("thisorthis.auto_detect", true)
	viper.SetDefault("thisorthis.poll_max_retries", 150)
	viper.SetDefault("thisorthis.poll_interval_secs", 2)
	viper.SetDefault("thisorthis.http_timeout_secs", 120)
	viper.SetDefault("thisorthis.continuation_threshold", 3800)
	viper.SetDefault("thisorthis.max_continuations", 10)
	viper.SetDefault("thisorthis.continuation_timeout_secs", 600)
	viper.SetDefault("thisorthis.anti_truncation", false)
	viper.SetDefault("pool.max_fail_count", 3)
	viper.SetDefault("pool.cooldown_seconds", 259200)
	viper.SetDefault("pool.quota_check_interval", "30m")
	viper.SetDefault("pool.token_refresh_interval", "50m")
	viper.SetDefault("pool.scheduling_mode", "deplete_first")
	viper.SetDefault("log.retention_days", 30)

	// env overrides: THIS2API_SERVER_PORT=9000
	viper.SetEnvPrefix("THIS2API")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		slog.Info("no config file found, using defaults and env vars")
	}

	if err := viper.Unmarshal(&C); err != nil {
		slog.Error("failed to unmarshal config", "error", err)
		panic(err)
	}

	// Initialize atomic log retention days from config
	LogRetentionDays.Store(int32(C.Log.RetentionDays))

	// Initialize atomic anti-truncation mode from config
	AntiTruncation.Store(C.ThisOrThis.AntiTruncation)

	// Initialize atomic scheduling mode from config
	mode := C.Pool.SchedulingMode
	if mode != "round_robin" && mode != "deplete_first" {
		mode = "deplete_first"
	}
	PoolSchedulingMode.Store(mode)
}

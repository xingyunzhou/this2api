package store

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func Init() {
	dbPath := config.C.Database.Path
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		slog.Error("failed to create database directory", "error", err)
		panic(err)
	}

	var err error
	DB, err = gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		slog.Error("failed to open database", "error", err)
		panic(err)
	}

	// Enable WAL mode for better concurrent read performance
	DB.Exec("PRAGMA journal_mode=WAL")
	DB.Exec("PRAGMA busy_timeout=5000")

	// Auto migrate
	if err := DB.AutoMigrate(
		&model.Account{},
		&model.APIKey{},
		&model.Admin{},
		&model.RequestLog{},
		&model.ModelAlias{},
	); err != nil {
		slog.Error("failed to auto migrate", "error", err)
		panic(err)
	}

	slog.Info("database initialized", "path", dbPath)
}

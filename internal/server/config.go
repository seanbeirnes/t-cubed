package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type Config struct {
	routerLogFile *os.File
	DEV_MODE bool
	PORT string
	CORS_ORIGINS []string
	GIN_MODE string
	DB *pgxpool.Pool
}

// Loads environment variables and establishes a db connection
// Use config.Cleanup() to close the db connection
func newConfig(ctx context.Context, port int) (*Config, error) {
	// Load environment variables
	err := godotenv.Load()
	if err != nil {
		slog.Error("Could not load .env file", "error", err)
	}
	DEV_MODE := false
	devMode := os.Getenv("DEV_MODE")
	if strings.ToLower(devMode) == "true" {
		slog.Info("DEV_MODE environment variable found.", "value", devMode)
		DEV_MODE = true
	}
	PORT := strconv.Itoa(port)
	slog.Info("Found PORT environment variable.", "value", PORT)

	tmpCorsOrigins := os.Getenv("CORS_ORIGINS")
	if tmpCorsOrigins == "" {
		return nil, errors.New("CORS_ORIGINS environment variable is not set")
	}
	CORS_ORIGINS := strings.Split(tmpCorsOrigins, ", ")
	GIN_MODE := os.Getenv("GIN_MODE")
	if GIN_MODE == "" {
		GIN_MODE = gin.ReleaseMode
		slog.Warn("No GIN_MODE environment variable found.", "default", GIN_MODE)
	} else {
		slog.Info("Found GIN_MODE environment variable.", "value", GIN_MODE)
	}
	DATABASE_URL := os.Getenv("DATABASE_URL")
	if DATABASE_URL == "" {
		return nil, errors.New("DATABASE_URL environment variable is not set")
	}

	// Create log file pointers
	routerLogFile, err := os.OpenFile("logs/requests.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("open gin log file: %w", err)
	}

	// Connect to database
	config, err := pgxpool.ParseConfig(DATABASE_URL)
	if err != nil {
		routerLogFile.Close()
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		routerLogFile.Close()
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	return &Config{
		routerLogFile: routerLogFile,
		DEV_MODE: DEV_MODE,
		PORT: PORT,
		CORS_ORIGINS: CORS_ORIGINS,
		GIN_MODE: GIN_MODE,
		DB: pool,
	}, nil
}

func (a *Config) Cleanup() {
	a.DB.Close()
}

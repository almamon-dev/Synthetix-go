package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	AppEnv             string
	APIPort            string
	DatabaseURL        string
	MigrateDatabaseURL string
	RedisURL           string
	JWTAccessSecret    string
	JWTRefreshSecret   string
	JWTAccessTTL       time.Duration
	JWTRefreshTTL      time.Duration
	CORSAllowOrigins   []string
}

// Load reads environment variables and applies safe development defaults.
func Load() Config {
	accessMin := getInt("JWT_ACCESS_TTL_MIN", 15)
	refreshHours := getInt("JWT_REFRESH_TTL_HOURS", 168)
	origins := strings.Split(getEnv("CORS_ALLOW_ORIGINS", "http://localhost:3000"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	dbURL := getEnv("DATABASE_URL", "postgres://erp:erp_secret@localhost:5432/erp_saas?sslmode=disable")

	return Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		APIPort:            getEnv("API_PORT", "8080"),
		DatabaseURL:        dbURL,
		MigrateDatabaseURL: getEnv("MIGRATE_DATABASE_URL", dbURL),
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTAccessSecret:    getEnv("JWT_ACCESS_SECRET", "dev-only-access-secret-change-me-32chars"),
		JWTRefreshSecret:   getEnv("JWT_REFRESH_SECRET", "dev-only-refresh-secret-change-me-32char"),
		JWTAccessTTL:       time.Duration(accessMin) * time.Minute,
		JWTRefreshTTL:      time.Duration(refreshHours) * time.Hour,
		CORSAllowOrigins:   origins,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}


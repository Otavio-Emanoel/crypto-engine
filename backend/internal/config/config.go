package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port               string
	LogLevel           int
	CORSAllowedOrigins []string
	JWTSecret          string
	JWTExpiresIn       time.Duration
	MongoURI           string
	MongoDB            string
	RedisAddr          string
	MinSpreadThreshold float64
	MaxTickAgeMs       int64
	BroadcastInterval  time.Duration
}

func Load() Config {
	return Config{
		Port:               getEnv("PORT", "8080"),
		LogLevel:           getEnvInt("LOG_LEVEL", 1),
		CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173")),
		JWTSecret:          getEnv("JWT_SECRET", "dev-secret-change-in-prod"),
		JWTExpiresIn:       time.Duration(getEnvInt("JWT_EXPIRES_HOURS", 24)) * time.Hour,
		MongoURI:           getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:            getEnv("MONGO_DB", "crypto_engine"),
		RedisAddr:          getEnv("REDIS_ADDR", "localhost:6379"),
		MinSpreadThreshold: getEnvFloat("MIN_SPREAD_THRESHOLD", 0.1),
		MaxTickAgeMs:       int64(getEnvInt("MAX_TICK_AGE_MS", 60000)),
		BroadcastInterval:  time.Duration(getEnvInt("BROADCAST_INTERVAL_MS", 1000)) * time.Millisecond,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return []string{"*"}
	}
	return out
}

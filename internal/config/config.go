package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port            string
	DatabaseURL     string
	RedisAddr       string
	DefaultTTLHours int
	BaseURL         string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	defaultTTL, _ := strconv.Atoi(getEnv("DEFAULT_TTL_HOURS", "1"))

	return &Config{
		Port:            getEnv("PORT", "8080"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://shortener:shortener@localhost:5432/shortener?sslmode=disable"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		DefaultTTLHours: defaultTTL,
		BaseURL:         getEnv("BASE_URL", "http://localhost:8080"),
	}, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

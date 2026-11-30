package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	Port    string
	Env     string

	JWTSecret      string
	JWTExpiryHours int

	MongoURI string
	MongoDB  string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	CORSOrigins    []string
	TrustedProxies []string

	RateLimitVotesPerMinute int
}

// Load reads configuration from a .env file (if present) and environment variables.
// Environment variables take precedence over .env values.
func Load() (*Config, error) {
	// Load .env file if it exists; ignore error if missing (env vars set directly)
	_ = godotenv.Load()

	cfg := &Config{
		Port:                    getEnv("PORT", "8080"),
		Env:                     getEnv("ENV", "development"),
		JWTSecret:               getEnv("JWT_SECRET", ""),
		MongoURI:                getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:                 getEnv("MONGO_DB", "livepoll"),
		RedisAddr:               getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:           getEnv("REDIS_PASSWORD", ""),
	}

	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET must be set")
	}

	var err error
	cfg.JWTExpiryHours, err = getEnvInt("JWT_EXPIRY_HOURS", 24)
	if err != nil {
		return nil, fmt.Errorf("invalid JWT_EXPIRY_HOURS: %w", err)
	}

	cfg.RedisDB, err = getEnvInt("REDIS_DB", 0)
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_DB: %w", err)
	}

	cfg.RateLimitVotesPerMinute, err = getEnvInt("RATE_LIMIT_VOTES_PER_MINUTE", 10)
	if err != nil {
		return nil, fmt.Errorf("invalid RATE_LIMIT_VOTES_PER_MINUTE: %w", err)
	}

	originsRaw := getEnv("CORS_ORIGINS", "http://localhost:5173")
	for _, o := range strings.Split(originsRaw, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}

	proxiesRaw := getEnv("TRUSTED_PROXIES", "127.0.0.1,::1")
	for _, p := range strings.Split(proxiesRaw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			cfg.TrustedProxies = append(cfg.TrustedProxies, p)
		}
	}

	return cfg, nil
}

// JWTExpiry returns the token lifetime as a time.Duration.
func (c *Config) JWTExpiry() time.Duration {
	return time.Duration(c.JWTExpiryHours) * time.Hour
}

// IsProduction reports whether the app is running in production mode.
func (c *Config) IsProduction() bool {
	return strings.EqualFold(c.Env, "production")
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	return strconv.Atoi(v)
}

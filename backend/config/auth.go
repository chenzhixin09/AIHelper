package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMySQLDSN          = "root:password@tcp(127.0.0.1:3306)/AIHelper?charset=utf8mb4&parseTime=True&loc=Local"
	defaultRedisAddr         = "127.0.0.1:6379"
	defaultAccessTokenMinute = 15
	defaultRefreshTokenHour  = 168
	defaultJWTSecret         = "change-me-in-production"
	defaultAuthTimeoutSecond = 5
)

type AuthConfig struct {
	MySQLDSN      string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	JWTSecret     string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	Timeout       time.Duration
}

func LoadAuthConfig() AuthConfig {
	mysqlDSN := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if mysqlDSN == "" {
		mysqlDSN = defaultMySQLDSN
	}

	redisAddr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	if redisAddr == "" {
		redisAddr = defaultRedisAddr
	}

	redisDB := 0
	if raw := strings.TrimSpace(os.Getenv("REDIS_DB")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			redisDB = parsed
		}
	}

	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if secret == "" {
		secret = defaultJWTSecret
	}

	accessMinutes := defaultAccessTokenMinute
	if raw := strings.TrimSpace(os.Getenv("JWT_ACCESS_MINUTES")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			accessMinutes = parsed
		}
	}

	refreshHours := defaultRefreshTokenHour
	if raw := strings.TrimSpace(os.Getenv("JWT_REFRESH_HOURS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			refreshHours = parsed
		}
	}

	timeoutSec := defaultAuthTimeoutSecond
	if raw := strings.TrimSpace(os.Getenv("AUTH_TIMEOUT_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			timeoutSec = parsed
		}
	}

	return AuthConfig{
		MySQLDSN:      mysqlDSN,
		RedisAddr:     redisAddr,
		RedisPassword: strings.TrimSpace(os.Getenv("REDIS_PASSWORD")),
		RedisDB:       redisDB,
		JWTSecret:     secret,
		AccessTTL:     time.Duration(accessMinutes) * time.Minute,
		RefreshTTL:    time.Duration(refreshHours) * time.Hour,
		Timeout:       time.Duration(timeoutSec) * time.Second,
	}
}

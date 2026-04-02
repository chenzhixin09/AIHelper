package config

import (
	"os"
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
	return AuthConfig{
		MySQLDSN:      envString("MYSQL_DSN", defaultMySQLDSN),
		RedisAddr:     envString("REDIS_ADDR", defaultRedisAddr),
		RedisPassword: strings.TrimSpace(os.Getenv("REDIS_PASSWORD")),
		RedisDB:       envIntWithMin("REDIS_DB", 0, 0),
		JWTSecret:     envString("JWT_SECRET", defaultJWTSecret),
		AccessTTL:     time.Duration(envIntWithMin("JWT_ACCESS_MINUTES", defaultAccessTokenMinute, 1)) * time.Minute,
		RefreshTTL:    time.Duration(envIntWithMin("JWT_REFRESH_HOURS", defaultRefreshTokenHour, 1)) * time.Hour,
		Timeout:       envDurationSeconds("AUTH_TIMEOUT_SECONDS", defaultAuthTimeoutSecond, 1),
	}
}

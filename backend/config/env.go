package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func envString(key string, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func envIntWithMin(key string, fallback int, min int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return maxInt(fallback, min)
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return maxInt(fallback, min)
	}
	return maxInt(parsed, min)
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDurationSeconds(key string, fallbackSeconds int, minSeconds int) time.Duration {
	seconds := envIntWithMin(key, fallbackSeconds, minSeconds)
	return time.Duration(seconds) * time.Second
}

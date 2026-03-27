package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL       = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	defaultModel         = "qwen-plus"
	defaultTimeoutSecond = 90
	defaultStreamTimeout = 300
)

// AIConfig defines runtime config for AI chat calls.
type AIConfig struct {
	BaseURL       string
	Model         string
	Timeout       time.Duration
	StreamTimeout time.Duration
}

// LoadAIConfig loads AI config from env with safe defaults.
func LoadAIConfig() AIConfig {
	baseURL := strings.TrimSpace(os.Getenv("DASHSCOPE_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	model := strings.TrimSpace(os.Getenv("DASHSCOPE_MODEL"))
	if model == "" {
		model = defaultModel
	}

	timeoutSeconds := defaultTimeoutSecond
	if raw := strings.TrimSpace(os.Getenv("AI_TIMEOUT_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			timeoutSeconds = parsed
		}
	}
	streamTimeoutSeconds := defaultStreamTimeout
	if raw := strings.TrimSpace(os.Getenv("AI_STREAM_TIMEOUT_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			streamTimeoutSeconds = parsed
		}
	}

	return AIConfig{
		BaseURL:       baseURL,
		Model:         model,
		Timeout:       time.Duration(timeoutSeconds) * time.Second,
		StreamTimeout: time.Duration(streamTimeoutSeconds) * time.Second,
	}
}

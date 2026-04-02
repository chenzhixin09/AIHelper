package config

import (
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
	return AIConfig{
		BaseURL:       envString("DASHSCOPE_BASE_URL", defaultBaseURL),
		Model:         envString("DASHSCOPE_MODEL", defaultModel),
		Timeout:       envDurationSeconds("AI_TIMEOUT_SECONDS", defaultTimeoutSecond, 1),
		StreamTimeout: envDurationSeconds("AI_STREAM_TIMEOUT_SECONDS", defaultStreamTimeout, 1),
	}
}

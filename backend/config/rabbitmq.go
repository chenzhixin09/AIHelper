package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRabbitURL          = "amqp://guest:guest@127.0.0.1:5672/"
	defaultChatPersistQueue   = "aihelper.chat.persist"
	defaultRabbitDialTimeoutS = 5
	defaultRabbitEnabled      = false
)

type RabbitMQConfig struct {
	Enabled      bool
	URL          string
	ChatPersistQ string
	DialTimeout  time.Duration
}

func LoadRabbitMQConfig() RabbitMQConfig {
	enabled := defaultRabbitEnabled
	if raw := strings.TrimSpace(os.Getenv("RABBITMQ_ENABLED")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err == nil {
			enabled = parsed
		}
	}

	url := strings.TrimSpace(os.Getenv("RABBITMQ_URL"))
	if url == "" {
		url = defaultRabbitURL
	}

	queue := strings.TrimSpace(os.Getenv("RABBITMQ_CHAT_PERSIST_QUEUE"))
	if queue == "" {
		queue = defaultChatPersistQueue
	}

	timeoutSec := defaultRabbitDialTimeoutS
	if raw := strings.TrimSpace(os.Getenv("RABBITMQ_DIAL_TIMEOUT_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			timeoutSec = parsed
		}
	}

	return RabbitMQConfig{
		Enabled:      enabled,
		URL:          url,
		ChatPersistQ: queue,
		DialTimeout:  time.Duration(timeoutSec) * time.Second,
	}
}

package config

import (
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
	return RabbitMQConfig{
		Enabled:      envBool("RABBITMQ_ENABLED", defaultRabbitEnabled),
		URL:          envString("RABBITMQ_URL", defaultRabbitURL),
		ChatPersistQ: envString("RABBITMQ_CHAT_PERSIST_QUEUE", defaultChatPersistQueue),
		DialTimeout:  envDurationSeconds("RABBITMQ_DIAL_TIMEOUT_SECONDS", defaultRabbitDialTimeoutS, 1),
	}
}

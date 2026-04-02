package storage

import (
	"AIHelper/config"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func GetRabbitConn(cfg config.RabbitMQConfig) (*amqp.Connection, error) {
	conn, err := amqp.DialConfig(cfg.URL, amqp.Config{
		Dial:      amqp.DefaultDial(cfg.DialTimeout),
		Heartbeat: 10 * time.Second,
		Locale:    "en_US",
	})
	if err != nil {
		return nil, err
	}
	log.Printf("rabbitmq connected queue=%s", cfg.ChatPersistQ)
	return conn, nil
}

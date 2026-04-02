package mq

import (
	"AIHelper/config"
	"AIHelper/dao"
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type ChatPersistPayload struct {
	SessionID        string `json:"session_id"`
	UserID           string `json:"user_id"`
	UserMessage      string `json:"user_message"`
	AssistantMessage string `json:"assistant_message"`
	UserSeq          int64  `json:"user_seq"`
	AssistantSeq     int64  `json:"assistant_seq"`
}

const (
	chatPersistPublishChanCap = 256
	chatPersistWorkerCount    = 5
	// prefetch 略大于 worker 数，减少 worker 空转
	chatPersistPrefetchCount = 10
)

type ChatPersistPublisher struct {
	ch        *amqp.Channel
	queue     string
	msgChan   chan []byte
	closeOnce sync.Once
	workerWg  sync.WaitGroup
}

func NewChatPersistPublisher(conn *amqp.Connection, cfg config.RabbitMQConfig) (*ChatPersistPublisher, error) {
	if conn == nil || !cfg.Enabled {
		return nil, nil
	}

	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}

	_, err = ch.QueueDeclare(
		cfg.ChatPersistQ,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		_ = ch.Close()
		return nil, err
	}

	p := &ChatPersistPublisher{
		ch:      ch,
		queue:   cfg.ChatPersistQ,
		msgChan: make(chan []byte, chatPersistPublishChanCap),
	}
	p.workerWg.Add(1)
	go p.publishLoop()
	return p, nil
}

func (p *ChatPersistPublisher) publishLoop() {
	defer p.workerWg.Done()
	for raw := range p.msgChan {
		pubCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := p.ch.PublishWithContext(pubCtx, "", p.queue, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         raw,
			Timestamp:    time.Now(),
		})
		cancel()
		if err != nil {
			log.Printf("chat persist publish failed: %v", err)
		}
	}
	_ = p.ch.Close()
}

func (p *ChatPersistPublisher) Close() error {
	if p == nil || p.ch == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		close(p.msgChan)
		p.workerWg.Wait()
	})
	return nil
}

func (p *ChatPersistPublisher) Publish(ctx context.Context, payload ChatPersistPayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	select {
	case p.msgChan <- raw:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type ChatPersistConsumer struct {
	conn       *amqp.Connection
	queue      string
	sessionDAO *dao.SessionDAO
}

func NewChatPersistConsumer(conn *amqp.Connection, cfg config.RabbitMQConfig, sessionDAO *dao.SessionDAO) *ChatPersistConsumer {
	if conn == nil || !cfg.Enabled || sessionDAO == nil {
		return nil
	}
	return &ChatPersistConsumer{
		conn:       conn,
		queue:      cfg.ChatPersistQ,
		sessionDAO: sessionDAO,
	}
}

func (c *ChatPersistConsumer) Start(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return err
	}

	_, err = ch.QueueDeclare(
		c.queue,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		_ = ch.Close()
		return err
	}

	if err = ch.Qos(chatPersistPrefetchCount, 0, false); err != nil {
		_ = ch.Close()
		return err
	}

	msgs, err := ch.Consume(
		c.queue,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		_ = ch.Close()
		return err
	}

	var wg sync.WaitGroup
	for i := 0; i < chatPersistWorkerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.worker(ctx, msgs)
		}()
	}

	poolDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(poolDone)
	}()

	select {
	case <-ctx.Done():
	case <-poolDone:
	}
	_ = ch.Close()
	wg.Wait()
	return nil
}

func (c *ChatPersistConsumer) worker(ctx context.Context, msgs <-chan amqp.Delivery) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-msgs:
			if !ok {
				return
			}
			if err := c.handleMessage(ctx, msg.Body); err != nil {
				log.Printf("chat persist consume failed: %v", err)
				_ = msg.Nack(false, true)
				continue
			}
			_ = msg.Ack(false)
		}
	}
}

func (c *ChatPersistConsumer) handleMessage(ctx context.Context, raw []byte) error {
	var payload ChatPersistPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}

	if err := c.sessionDAO.InsertMessage(ctx, payload.SessionID, payload.UserID, payload.UserMessage, true, payload.UserSeq); err != nil {
		return err
	}
	if err := c.sessionDAO.InsertMessage(ctx, payload.SessionID, payload.UserID, payload.AssistantMessage, false, payload.AssistantSeq); err != nil {
		return err
	}
	if err := c.sessionDAO.TouchSession(ctx, payload.SessionID, payload.UserID); err != nil {
		log.Printf("touch session failed after async persist session_id=%s user_id=%s err=%v", payload.SessionID, payload.UserID, err)
	}
	return nil
}

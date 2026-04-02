package mq

import (
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/model"
	"AIHelper/rag"
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RAGIndexTask struct {
	DocID    string `json:"doc_id"`
	UserID   string `json:"user_id"`
	FileName string `json:"file_name"`
	Content  string `json:"content"`
}

type RAGIndexPublisher struct {
	ch        *amqp.Channel
	queue     string
	msgChan   chan []byte
	closeOnce sync.Once
	workerWg  sync.WaitGroup
}

func NewRAGIndexPublisher(conn *amqp.Connection, cfg config.RAGConfig, rabbitCfg config.RabbitMQConfig) (*RAGIndexPublisher, error) {
	if conn == nil || !rabbitCfg.Enabled || !cfg.Enabled {
		return nil, nil
	}
	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}
	_, err = ch.QueueDeclare(cfg.IndexQueue, true, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return nil, err
	}
	p := &RAGIndexPublisher{
		ch:      ch,
		queue:   cfg.IndexQueue,
		msgChan: make(chan []byte, 256),
	}
	p.workerWg.Add(1)
	go p.publishLoop()
	return p, nil
}

func (p *RAGIndexPublisher) publishLoop() {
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
			log.Printf("rag index task publish failed: %v", err)
		}
	}
	_ = p.ch.Close()
}

func (p *RAGIndexPublisher) Publish(ctx context.Context, payload RAGIndexTask) error {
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

func (p *RAGIndexPublisher) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		close(p.msgChan)
		p.workerWg.Wait()
	})
	return nil
}

type RAGIndexConsumer struct {
	conn    *amqp.Connection
	cfg     config.RAGConfig
	docDAO  *dao.RAGDocDAO
	indexer *rag.RAGIndexer
}

func NewRAGIndexConsumer(conn *amqp.Connection, cfg config.RAGConfig, rabbitCfg config.RabbitMQConfig, docDAO *dao.RAGDocDAO, indexer *rag.RAGIndexer) *RAGIndexConsumer {
	if conn == nil || !rabbitCfg.Enabled || !cfg.Enabled || docDAO == nil || indexer == nil {
		return nil
	}
	return &RAGIndexConsumer{
		conn:    conn,
		cfg:     cfg,
		docDAO:  docDAO,
		indexer: indexer,
	}
}

func (c *RAGIndexConsumer) Start(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return err
	}
	_, err = ch.QueueDeclare(c.cfg.IndexQueue, true, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return err
	}
	if err = ch.Qos(c.cfg.WorkerPrefetch, 0, false); err != nil {
		_ = ch.Close()
		return err
	}
	msgs, err := ch.Consume(c.cfg.IndexQueue, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return err
	}

	var wg sync.WaitGroup
	for i := 0; i < c.cfg.WorkerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.worker(ctx, msgs)
		}()
	}

	<-ctx.Done()
	_ = ch.Close()
	wg.Wait()
	return nil
}

func (c *RAGIndexConsumer) worker(ctx context.Context, msgs <-chan amqp.Delivery) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-msgs:
			if !ok {
				return
			}
			if err := c.handleTask(ctx, msg.Body); err != nil {
				log.Printf("rag index consume failed: %v", err)
				_ = msg.Nack(false, true)
				continue
			}
			_ = msg.Ack(false)
		}
	}
}

// 处理文档建库
func (c *RAGIndexConsumer) handleTask(ctx context.Context, raw []byte) error {
	var task RAGIndexTask
	if err := json.Unmarshal(raw, &task); err != nil {
		return err
	}

	doc, err := c.docDAO.GetByIDAnyUser(ctx, task.DocID)
	if err != nil {
		return err
	}

	// 文档原文只走异步任务，不落 MySQL。
	if task.Content == "" {
		_ = c.docDAO.MarkFailed(ctx, task.DocID, "empty content in index task")
		return nil
	}

	fileName := doc.FileName
	if fileName == "" {
		fileName = task.FileName
	}
	_, err = c.indexer.Index(ctx, rag.DocMeta{
		DocID:    doc.DocID,
		UserID:   doc.UserID,
		FileName: fileName,
	}, task.Content)
	if err != nil {
		_ = c.docDAO.MarkFailed(ctx, doc.DocID, err.Error())
		return err
	}
	if err = c.docDAO.MarkReady(ctx, doc.DocID); err != nil {
		return err
	}
	if doc.Status == model.RAGDocStatusFailed {
		log.Printf("rag doc recovered from failed state doc_id=%s", doc.DocID)
	}
	return nil
}

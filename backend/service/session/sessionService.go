package session

import (
	"AIHelper/ai"
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/go-redis/redis/v8"
)

var (
	ErrBadRequest   = errors.New("bad request")
	ErrInternal     = errors.New("internal error")
	ErrUnauthorized = errors.New("unauthorized")
)

const (
	contextCacheLimit = 20
	contextCacheTTL   = 24 * time.Hour
)

type Service struct {
	sessionDAO *dao.SessionDAO
	redis      *redis.Client
	aiCfg      config.AIConfig
	models     *ai.AIModelFactory
}

func NewService(sessionDAO *dao.SessionDAO, redisClient *redis.Client, models *ai.AIModelFactory) *Service {
	if models == nil {
		models = ai.GetGlobalFactory()
	}
	return &Service{
		sessionDAO: sessionDAO,
		redis:      redisClient,
		aiCfg:      config.LoadAIConfig(),
		models:     models,
	}
}

func (s *Service) Chat(ctx context.Context, userID string, sessionID string, request string, modelType string) (newSessionID string, reply string, err error) {
	message := strings.TrimSpace(request)
	if message == "" {
		return sessionID, "", ErrBadRequest
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	aiModel := s.models.Get(modelType)
	if aiModel == nil {
		return sessionID, "", ErrInternal
	}

	// 1) 读历史（若 session_id 为空则创建新 session）
	title := message
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}

	newID := sessionID
	if newID == "" {
		newID, err = s.sessionDAO.CreateSession(timeoutCtx, userID, title)
		if err != nil {
			return "", "", ErrInternal
		}
	} else {
		ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, newID, userID)
		if err != nil {
			return "", "", ErrInternal
		}
		if !ok {
			return newID, "", ErrUnauthorized
		}
	}

	// 2) Redis 作为上下文主来源：先确保上下文存在，再追加当前用户消息并从 Redis 读取
	if _, err = s.buildContextFromRedisOrDB(timeoutCtx, userID, newID); err != nil {
		return newID, "", ErrInternal
	}
	userMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   message,
		IsUser:    true,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(timeoutCtx, userID, newID, userMsg); appendErr != nil {
		log.Printf("[chat] append user message to redis failed user_id=%s session_id=%s err=%v", userID, newID, appendErr)
	}
	history, err := s.buildContextFromRedisOrDB(timeoutCtx, userID, newID)
	if err != nil {
		return newID, "", ErrInternal
	}

	// 3) 组装 LLM 输入（从 Redis 读取到的上下文）
	llmMessages := s.toLLMMessages(history)
	replyText, err := aiModel.Generate(timeoutCtx, llmMessages)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || timeoutCtx.Err() == context.DeadlineExceeded {

		} else if errors.Is(err, context.Canceled) || timeoutCtx.Err() == context.Canceled {
		} else {
		}
		return newID, "", ErrInternal
	}

	assistantMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   replyText,
		IsUser:    false,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(timeoutCtx, userID, newID, assistantMsg); appendErr != nil {
		log.Printf("[chat] append assistant message to redis failed user_id=%s session_id=%s err=%v", userID, newID, appendErr)
	}
	// 4) Redis 更新后再落库
	if err := s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, message, true); err != nil {
		return newID, "", ErrInternal
	}
	if err := s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, replyText, false); err != nil {
		log.Printf("[chat] insert assistant message failed user_id=%s session_id=%s err=%v", userID, newID, err)
		return newID, "", ErrInternal
	}
	_ = s.sessionDAO.TouchSession(timeoutCtx, newID, userID)

	return newID, replyText, nil
}

func (s *Service) ChatStream(
	ctx context.Context,
	userID string,
	sessionID string,
	request string,
	modelType string,
	onSessionID func(sessionID string) error,
	onChunk func(chunk string) error,
) (newSessionID string, reply string, err error) {
	message := strings.TrimSpace(request)
	if message == "" {
		return sessionID, "", ErrBadRequest
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	aiModel := s.models.Get(modelType)
	if aiModel == nil {
		return sessionID, "", ErrInternal
	}

	title := message
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}

	newID := sessionID
	if newID == "" {
		newID, err = s.sessionDAO.CreateSession(timeoutCtx, userID, title)
		if err != nil {
			return "", "", ErrInternal
		}
	} else {
		ok, checkErr := s.sessionDAO.SessionBelongsToUser(timeoutCtx, newID, userID)
		if checkErr != nil {
			return "", "", ErrInternal
		}
		if !ok {
			return newID, "", ErrUnauthorized
		}
	}

	// 新会话/旧会话都统一先发送 session_id，便于前端尽早确认当前会话上下文。
	if onSessionID != nil {
		if err = onSessionID(newID); err != nil {
			return newID, "", err
		}
	}

	if _, err = s.buildContextFromRedisOrDB(timeoutCtx, userID, newID); err != nil {
		return newID, "", ErrInternal
	}
	userMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   message,
		IsUser:    true,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(timeoutCtx, userID, newID, userMsg); appendErr != nil {
		log.Printf("[chat-stream] append user message to redis failed user_id=%s session_id=%s err=%v", userID, newID, appendErr)
	}
	history, err := s.buildContextFromRedisOrDB(timeoutCtx, userID, newID)
	if err != nil {
		return newID, "", ErrInternal
	}

	llmMessages := s.toLLMMessages(history)

	replyText, err := aiModel.GenerateStream(timeoutCtx, llmMessages, onChunk)
	if err != nil {
		return newID, "", ErrInternal
	}

	assistantMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   replyText,
		IsUser:    false,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(timeoutCtx, userID, newID, assistantMsg); appendErr != nil {
		log.Printf("[chat-stream] append assistant message to redis failed user_id=%s session_id=%s err=%v", userID, newID, appendErr)
	}
	if err = s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, message, true); err != nil {
		return newID, "", ErrInternal
	}
	if err = s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, replyText, false); err != nil {
		log.Printf("[chat-stream] insert assistant message failed user_id=%s session_id=%s err=%v", userID, newID, err)
		return newID, "", ErrInternal
	}
	_ = s.sessionDAO.TouchSession(timeoutCtx, newID, userID)

	return newID, replyText, nil
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]model.Session, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrUnauthorized
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	sessions, err := s.sessionDAO.ListSessionsByUser(timeoutCtx, userID)
	if err != nil {
		log.Printf("session list failed: %v", err)
		return nil, ErrInternal
	}
	return sessions, nil
}

func (s *Service) ListMessages(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrBadRequest
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, sessionID, userID)
	if err != nil {
		log.Printf("session check belongs failed: %v", err)
		return nil, ErrInternal
	}
	if !ok {
		return nil, ErrUnauthorized
	}

	messages, err := s.sessionDAO.ListMessagesBySession(timeoutCtx, sessionID)
	if err != nil {
		log.Printf("session message list failed: %v", err)
		return nil, ErrInternal
	}
	if warmErr := s.warmupRecent20ToRedis(timeoutCtx, userID, sessionID); warmErr != nil {
		log.Printf("session warmup redis failed user_id=%s session_id=%s err=%v", userID, sessionID, warmErr)
	}
	return messages, nil
}

func (s *Service) toLLMMessages(history []model.Message) []*schema.Message {
	llmMessages := make([]*schema.Message, 0, len(history))
	for _, m := range history {
		role := schema.RoleType("assistant")
		if m.IsUser {
			role = schema.RoleType("user")
		}
		llmMessages = append(llmMessages, &schema.Message{
			Role:    role,
			Content: m.Content,
		})
	}
	return llmMessages
}

func (s *Service) buildContextFromRedisOrDB(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if s.redis == nil {
		return s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	}

	cached, err := s.getContextFromRedis(ctx, userID, sessionID)
	if err == nil && len(cached) > 0 {
		return cached, nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		log.Printf("redis get context failed user_id=%s session_id=%s err=%v", userID, sessionID, err)
	}

	history, dbErr := s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	if dbErr != nil {
		return nil, dbErr
	}
	if setErr := s.setContextToRedis(ctx, userID, sessionID, history); setErr != nil {
		log.Printf("redis set context failed user_id=%s session_id=%s err=%v", userID, sessionID, setErr)
	}
	return history, nil
}

func (s *Service) warmupRecent20ToRedis(ctx context.Context, userID string, sessionID string) error {
	if s.redis == nil {
		return nil
	}
	history, err := s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	if err != nil {
		return err
	}
	return s.setContextToRedis(ctx, userID, sessionID, history)
}

func (s *Service) appendMessageToRedis(ctx context.Context, userID string, sessionID string, msg model.Message) error {
	history, err := s.buildContextFromRedisOrDB(ctx, userID, sessionID)
	if err != nil {
		return err
	}
	history = append(history, msg)
	history = s.trimContextTo20(history)
	return s.setContextToRedis(ctx, userID, sessionID, history)
}

func (s *Service) trimContextTo20(messages []model.Message) []model.Message {
	if len(messages) <= contextCacheLimit {
		return messages
	}
	return messages[len(messages)-contextCacheLimit:]
}

func (s *Service) getContextFromRedis(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if s.redis == nil {
		return nil, redis.Nil
	}
	raw, err := s.redis.Get(ctx, s.contextRedisKey(userID, sessionID)).Result()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, redis.Nil
	}
	var history []model.Message
	if err = json.Unmarshal([]byte(raw), &history); err != nil {
		return nil, err
	}
	return history, nil
}

func (s *Service) setContextToRedis(ctx context.Context, userID string, sessionID string, messages []model.Message) error {
	if s.redis == nil {
		return nil
	}
	messages = s.trimContextTo20(messages)
	raw, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	return s.redis.Set(ctx, s.contextRedisKey(userID, sessionID), raw, contextCacheTTL).Err()
}

func (s *Service) contextRedisKey(userID string, sessionID string) string {
	return fmt.Sprintf("chat_ctx:%s:%s", userID, sessionID)
}

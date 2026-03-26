package session

import (
	"AIHelper/ai"
	"AIHelper/config"
	"AIHelper/dao"
	"context"
	"errors"
	"github.com/cloudwego/eino/schema"
	"log"
	"strings"
)

var (
	ErrBadRequest   = errors.New("bad request")
	ErrInternal     = errors.New("internal error")
	ErrUnauthorized = errors.New("unauthorized")
)

type Service struct {
	sessionDAO *dao.SessionDAO
	aiCfg      config.AIConfig
	models     *ai.AIModelFactory
}

func NewService(sessionDAO *dao.SessionDAO, models *ai.AIModelFactory) *Service {
	if models == nil {
		models = ai.GetGlobalFactory()
	}
	return &Service{
		sessionDAO: sessionDAO,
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

	model := s.models.Get(modelType)
	if model == nil {
		log.Printf("session chat model unavailable, requested_type=%s", modelType)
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
			log.Printf("session create failed: %v", err)
			return "", "", ErrInternal
		}
	} else {
		ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, newID, userID)
		if err != nil {
			log.Printf("session check belongs failed: %v", err)
			return "", "", ErrInternal
		}
		if !ok {
			return newID, "", ErrUnauthorized
		}
	}

	history, err := s.sessionDAO.GetRecentMessages(timeoutCtx, newID, 20)
	if err != nil {
		log.Printf("session get history failed: %v", err)
		return newID, "", ErrInternal
	}

	// 2) 组装 LLM 输入：历史 + 当前消息
	var llmMessages []*schema.Message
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
	llmMessages = append(llmMessages, &schema.Message{
		Role:    schema.RoleType("user"),
		Content: message,
	})

	// 3) 先写入用户消息，再调用 LLM
	if err := s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, message, true); err != nil {
		log.Printf("session insert user message failed: %v", err)
		return newID, "", ErrInternal
	}

	replyText, err := model.Generate(timeoutCtx, llmMessages)
	if err != nil {
		log.Printf("session chat generate failed: %v", err)
		return newID, "", ErrInternal
	}

	// 4) 写入 assistant 消息
	if err := s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, replyText, false); err != nil {
		log.Printf("session insert assistant message failed: %v", err)
		return newID, "", ErrInternal
	}
	_ = s.sessionDAO.TouchSession(timeoutCtx, newID, userID)

	return newID, replyText, nil
}

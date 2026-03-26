package session

import (
	"AIHelper/ai"
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/model"
	"context"
	"errors"
	"log"
	"strings"

	"github.com/cloudwego/eino/schema"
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

	history, err := s.sessionDAO.GetRecentMessages(timeoutCtx, newID, 20)
	if err != nil {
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
		return newID, "", ErrInternal
	}
	replyText, err := model.Generate(timeoutCtx, llmMessages)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || timeoutCtx.Err() == context.DeadlineExceeded {

		} else if errors.Is(err, context.Canceled) || timeoutCtx.Err() == context.Canceled {
		} else {
		}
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

	model := s.models.Get(modelType)
	if model == nil {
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

	history, err := s.sessionDAO.GetRecentMessages(timeoutCtx, newID, 20)
	if err != nil {
		return newID, "", ErrInternal
	}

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

	if err = s.sessionDAO.InsertMessage(timeoutCtx, newID, userID, message, true); err != nil {
		return newID, "", ErrInternal
	}

	replyText, err := model.GenerateStream(timeoutCtx, llmMessages, onChunk)
	if err != nil {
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
	return messages, nil
}

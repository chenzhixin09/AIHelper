package session

import (
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/storage"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/schema"
)

var (
	ErrBadRequest   = errors.New("bad request")
	ErrInternal     = errors.New("internal error")
	ErrUnauthorized = errors.New("unauthorized")
)

func Chat(ctx context.Context, userID string, sessionID string, request string) (newSessionID string, reply string, err error) {
	message := strings.TrimSpace(request)
	if message == "" {
		return sessionID, "", ErrBadRequest
	}

	cfg := config.LoadAIConfig()

	apiKey := os.Getenv("DASHSCOPE_API_KEY")
	if apiKey == "" {
		log.Println("session chat config error: DASHSCOPE_API_KEY is empty")
		return sessionID, "", ErrInternal
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	llm, err := openai.NewChatModel(timeoutCtx, &openai.ChatModelConfig{
		APIKey:  apiKey,
		BaseURL: cfg.BaseURL,
		Model:   cfg.Model,
	})
	if err != nil {
		log.Printf("session chat model init failed: %v", err)
		return sessionID, "", ErrInternal
	}

	// 1) 读历史（若 session_id 为空则创建新 session）
	db, err := storage.GetMySQL()
	if err != nil {
		log.Printf("session get mysql failed: %v", err)
		return sessionID, "", ErrInternal
	}
	sessionDAO := dao.NewSessionDAO(db)

	title := message
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}

	newID := sessionID
	if newID == "" {
		newID, err = sessionDAO.CreateSession(timeoutCtx, userID, title)
		if err != nil {
			log.Printf("session create failed: %v", err)
			return "", "", ErrInternal
		}
	} else {
		ok, err := sessionDAO.SessionBelongsToUser(timeoutCtx, newID, userID)
		if err != nil {
			log.Printf("session check belongs failed: %v", err)
			return "", "", ErrInternal
		}
		if !ok {
			return newID, "", ErrUnauthorized
		}
	}

	history, err := sessionDAO.GetRecentMessages(timeoutCtx, newID, 20)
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

	// 3) 调用 LLM
	response, err := llm.Generate(timeoutCtx, llmMessages)
	if err != nil {
		log.Printf("session chat generate failed: %v", err)
		return newID, "", ErrInternal
	}

	// 4) 写入历史（user + assistant）
	if err := sessionDAO.InsertMessage(timeoutCtx, newID, userID, message, true); err != nil {
		log.Printf("session insert user message failed: %v", err)
		return newID, "", ErrInternal
	}
	if err := sessionDAO.InsertMessage(timeoutCtx, newID, userID, response.Content, false); err != nil {
		log.Printf("session insert assistant message failed: %v", err)
		return newID, "", ErrInternal
	}
	_ = sessionDAO.TouchSession(timeoutCtx, newID, userID)

	return newID, response.Content, nil
}

// Parse user_id from jwt subject if needed.
// Kept for future extension; current controller passes userID directly.
func ParseUserIDFromString(v string) (string, error) {
	if strings.TrimSpace(v) == "" {
		return "", errors.New("empty userID")
	}
	return fmt.Sprintf("%s", v), nil
}

package session

import (
	"AIHelper/common"
	"AIHelper/middleware"
	sessionService "AIHelper/service/session"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type ChatRequest struct {
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
	Message   string `json:"message"`
	ModelType string `json:"model_type"`
	RAGMode   string `json:"rag_mode"`
}

type RenameSessionRequest struct {
	Title string `json:"title"`
}

type Handler struct {
	sessionSvc *sessionService.Service
}

func NewHandler(sessionSvc *sessionService.Service) *Handler {
	return &Handler{sessionSvc: sessionSvc}
}

// Chat 接收参数，调用service，响应结果
func (h *Handler) Chat(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	// 已由鉴权中间件统一验证并注入用户信息。
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	newSessionID, reply, err := h.sessionSvc.Chat(c.Request.Context(), userID, req.SessionID, req.Message, req.ModelType, req.RAGMode)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "message 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
			return
		}
		if errors.Is(err, sessionService.ErrTimeout) {
			common.Fail(c, http.StatusGatewayTimeout, 50001, "模型响应超时，请稍后重试")
			return
		}
		common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		return
	}

	common.Success(c, gin.H{
		"session_id": newSessionID,
		"reply":      reply,
	})
}

func (h *Handler) ChatStream(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		common.Fail(c, http.StatusInternalServerError, 50000, "服务不支持流式输出")
		return
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	flusher.Flush()

	writeEvent := func(event string, payload any) error {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, raw); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	newSessionID, reply, err := h.sessionSvc.ChatStream(
		c.Request.Context(),
		userID,
		req.SessionID,
		req.Message,
		req.ModelType,
		req.RAGMode,
		func(sessionID string) error {
			return writeEvent("session", gin.H{"session_id": sessionID})
		},
		func(chunk string) error {
			if chunk == "" {
				return nil
			}
			return writeEvent("delta", gin.H{"delta": chunk})
		},
	)
	if err != nil {
		msg := "服务繁忙，请稍后重试"
		if errors.Is(err, sessionService.ErrBadRequest) {
			msg = "message 不能为空"
		} else if errors.Is(err, sessionService.ErrUnauthorized) {
			msg = "session 不属于当前用户"
		} else if errors.Is(err, sessionService.ErrTimeout) {
			msg = "模型响应超时，请稍后重试"
		}
		_ = writeEvent("error", gin.H{"message": msg})
		return
	}

	_ = writeEvent("done", gin.H{
		"session_id": newSessionID,
		"reply":      reply,
	})
}

type SessionItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MessageItem struct {
	ID        uint      `json:"id"`
	SessionID string    `json:"session_id"`
	Content   string    `json:"content"`
	IsUser    bool      `json:"is_user"`
	Seq       int64     `json:"seq"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) ListSessions(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	sessions, err := h.sessionSvc.ListSessions(c.Request.Context(), userID)
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		return
	}

	resp := make([]SessionItem, 0, len(sessions))
	for _, s := range sessions {
		resp = append(resp, SessionItem{
			ID:        s.ID,
			Title:     s.Title,
			UpdatedAt: s.UpdatedAt,
		})
	}
	common.Success(c, gin.H{"sessions": resp})
}

func (h *Handler) ListMessages(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	sessionID := c.Param("session_id")

	messages, err := h.sessionSvc.ListMessages(c.Request.Context(), userID, sessionID)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "session_id 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
			return
		}
		common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		return
	}

	resp := make([]MessageItem, 0, len(messages))
	for _, m := range messages {
		resp = append(resp, MessageItem{
			ID:        m.ID,
			SessionID: m.SessionID,
			Content:   m.Content,
			IsUser:    m.IsUser,
			Seq:       m.Seq,
			CreatedAt: m.CreatedAt,
		})
	}
	common.Success(c, gin.H{"messages": resp})
}

func (h *Handler) DeleteSession(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	sessionID := c.Param("session_id")

	err := h.sessionSvc.DeleteSession(c.Request.Context(), userID, sessionID)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "session_id 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
			return
		}
		common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		return
	}
	common.Success(c, gin.H{"deleted": true})
}

func (h *Handler) RenameSession(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	sessionID := c.Param("session_id")

	var req RenameSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	err := h.sessionSvc.RenameSession(c.Request.Context(), userID, sessionID, req.Title)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "session_id/title 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
			return
		}
		common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		return
	}
	common.Success(c, gin.H{"renamed": true})
}

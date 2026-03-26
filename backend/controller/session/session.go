package session

import (
	"AIHelper/common"
	"AIHelper/middleware"
	sessionService "AIHelper/service/session"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ChatRequest struct {
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
	Message   string `json:"message"`
	ModelType string `json:"model_type"`
}

type Handler struct {
	sessionSvc *sessionService.Service
}

func NewHandler(sessionSvc *sessionService.Service) *Handler {
	return &Handler{
		sessionSvc: sessionSvc,
	}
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

	newSessionID, reply, err := h.sessionSvc.Chat(c.Request.Context(), userID, req.SessionID, req.Message, req.ModelType)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "message 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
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

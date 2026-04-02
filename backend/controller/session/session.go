package session

import (
	"AIHelper/common"
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/middleware"
	"AIHelper/model"
	"AIHelper/mq"
	"AIHelper/rag"
	sessionService "AIHelper/service/session"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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
	ragDocDAO  *dao.RAGDocDAO
	ragPub     *mq.RAGIndexPublisher
	ragRet     *rag.Retriever
	ragCfg     config.RAGConfig
}

func NewHandler(sessionSvc *sessionService.Service, ragDocDAO *dao.RAGDocDAO, ragPub *mq.RAGIndexPublisher, ragRet *rag.Retriever, ragCfg config.RAGConfig) *Handler {
	return &Handler{
		sessionSvc: sessionSvc,
		ragDocDAO:  ragDocDAO,
		ragPub:     ragPub,
		ragRet:     ragRet,
		ragCfg:     ragCfg,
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

func (h *Handler) UploadRAGDoc(c *gin.Context) {
	if h.ragDocDAO == nil {
		common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		return
	}
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "缺少 file 文件")
		return
	}
	if fileHeader.Size > h.ragCfg.UploadMaxBytes {
		common.Fail(c, http.StatusBadRequest, 40002, "文件大小超出限制")
		return
	}
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if _, ok := h.ragCfg.AllowedExtensions[ext]; !ok {
		common.Fail(c, http.StatusBadRequest, 40003, "仅支持 txt/md 文件")
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "读取上传文件失败")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, h.ragCfg.UploadMaxBytes+1))
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "读取上传文件失败")
		return
	}
	if int64(len(raw)) > h.ragCfg.UploadMaxBytes {
		common.Fail(c, http.StatusBadRequest, 40002, "文件大小超出限制")
		return
	}

	docID := uuid.NewString()
	if err = h.ragDocDAO.Create(context.Background(), model.RAGDoc{
		DocID:    docID,
		UserID:   userID,
		FileName: fileHeader.Filename,
		Ext:      ext,
		Status:   model.RAGDocStatusProcessing,
	}); err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "保存文档失败")
		return
	}

	if h.ragPub != nil {
		if err = h.ragPub.Publish(c.Request.Context(), mq.RAGIndexTask{
			DocID:    docID,
			UserID:   userID,
			FileName: fileHeader.Filename,
			Content:  string(raw),
		}); err != nil {
			_ = h.ragDocDAO.MarkFailed(c.Request.Context(), docID, err.Error())
			common.Fail(c, http.StatusInternalServerError, 50000, "提交异步索引任务失败")
			return
		}
	} else {
		_ = h.ragDocDAO.MarkFailed(c.Request.Context(), docID, "rag publisher not configured")
		common.Fail(c, http.StatusServiceUnavailable, 50011, "异步索引未配置")
		return
	}

	common.Success(c, gin.H{
		"doc_id":  docID,
		"status":  model.RAGDocStatusProcessing,
		"message": "文档已入队，正在索引",
	})
}

func (h *Handler) ListRAGDocs(c *gin.Context) {
	if h.ragDocDAO == nil {
		common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		return
	}
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	docs, err := h.ragDocDAO.ListByUser(c.Request.Context(), userID, 100)
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "查询文档失败")
		return
	}
	common.Success(c, gin.H{"docs": docs})
}

func (h *Handler) DeleteRAGDoc(c *gin.Context) {
	if h.ragDocDAO == nil {
		common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		return
	}
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	docID := strings.TrimSpace(c.Param("doc_id"))
	if docID == "" {
		common.Fail(c, http.StatusBadRequest, 40002, "doc_id 不能为空")
		return
	}
	if _, err := h.ragDocDAO.GetByID(c.Request.Context(), userID, docID); err != nil {
		common.Fail(c, http.StatusNotFound, 40404, "文档不存在")
		return
	}
	if h.ragRet != nil {
		if err := h.ragRet.DeleteDocChunks(c.Request.Context(), userID, docID); err != nil {
			common.Fail(c, http.StatusInternalServerError, 50000, "删除文档向量失败")
			return
		}
	}
	if err := h.ragDocDAO.DeleteByID(c.Request.Context(), userID, docID); err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "删除文档失败")
		return
	}
	common.Success(c, gin.H{"deleted": true, "doc_id": docID})
}

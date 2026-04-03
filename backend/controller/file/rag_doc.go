package file

import (
	"AIHelper/common"
	"AIHelper/middleware"
	"AIHelper/model"
	fileService "AIHelper/service/file"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc *fileService.Service
}

func NewHandler(svc *fileService.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) UploadRAGDoc(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "缺少 file 文件")
		return
	}
	maxBytes := int64(0)
	if h.svc != nil {
		maxBytes = h.svc.UploadMaxBytes()
	}
	if maxBytes > 0 && fileHeader.Size > maxBytes {
		common.Fail(c, http.StatusBadRequest, 40002, "文件大小超出限制")
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "读取上传文件失败")
		return
	}
	defer f.Close()
	limit := maxBytes + 1
	if limit <= 0 {
		limit = 1 << 20
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		common.Fail(c, http.StatusInternalServerError, 50000, "读取上传文件失败")
		return
	}
	if maxBytes > 0 && int64(len(raw)) > maxBytes {
		common.Fail(c, http.StatusBadRequest, 40002, "文件大小超出限制")
		return
	}

	docID, err := h.svc.UploadRAGDoc(c.Request.Context(), userID, fileHeader.Filename, raw)
	if err != nil {
		switch {
		case errors.Is(err, fileService.ErrRAGNotConfigured):
			common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		case errors.Is(err, fileService.ErrMissingUploadFile):
			common.Fail(c, http.StatusBadRequest, 40001, "缺少 file 文件")
		case errors.Is(err, fileService.ErrFileTooLarge):
			common.Fail(c, http.StatusBadRequest, 40002, "文件大小超出限制")
		case errors.Is(err, fileService.ErrExtensionNotAllowed):
			common.Fail(c, http.StatusBadRequest, 40003, "仅支持 txt/md 文件")
		case errors.Is(err, fileService.ErrPublisherNotConfigured):
			common.Fail(c, http.StatusServiceUnavailable, 50011, "异步索引未配置")
		case errors.Is(err, fileService.ErrSaveDoc):
			common.Fail(c, http.StatusInternalServerError, 50000, "保存文档失败")
		case errors.Is(err, fileService.ErrPublishIndex):
			common.Fail(c, http.StatusInternalServerError, 50000, "提交异步索引任务失败")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		}
		return
	}

	common.Success(c, gin.H{
		"doc_id":  docID,
		"status":  model.RAGDocStatusProcessing,
		"message": "文档已入队，正在索引",
	})
}

func (h *Handler) ListRAGDocs(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)

	docs, err := h.svc.ListRAGDocs(c.Request.Context(), userID)
	if err != nil {
		switch {
		case errors.Is(err, fileService.ErrRAGNotConfigured):
			common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		case errors.Is(err, fileService.ErrListDocs):
			common.Fail(c, http.StatusInternalServerError, 50000, "查询文档失败")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "查询文档失败")
		}
		return
	}
	common.Success(c, gin.H{"docs": docs})
}

func (h *Handler) DeleteRAGDoc(c *gin.Context) {
	userIDInt64 := c.MustGet(middleware.ContextUserIDKey).(int64)
	userID := fmt.Sprintf("%d", userIDInt64)
	docID := strings.TrimSpace(c.Param("doc_id"))

	if err := h.svc.DeleteRAGDoc(c.Request.Context(), userID, docID); err != nil {
		switch {
		case errors.Is(err, fileService.ErrRAGNotConfigured):
			common.Fail(c, http.StatusServiceUnavailable, 50010, "知识库未配置")
		case errors.Is(err, fileService.ErrEmptyDocID):
			common.Fail(c, http.StatusBadRequest, 40002, "doc_id 不能为空")
		case errors.Is(err, fileService.ErrDocNotFound):
			common.Fail(c, http.StatusNotFound, 40404, "文档不存在")
		case errors.Is(err, fileService.ErrDeleteVector):
			common.Fail(c, http.StatusInternalServerError, 50000, "删除文档向量失败")
		case errors.Is(err, fileService.ErrDeleteDoc):
			common.Fail(c, http.StatusInternalServerError, 50000, "删除文档失败")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "删除文档失败")
		}
		return
	}
	common.Success(c, gin.H{"deleted": true, "doc_id": docID})
}

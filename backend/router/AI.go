package router

import (
	fileController "AIHelper/controller/file"
	session "AIHelper/controller/session"

	"github.com/gin-gonic/gin"
)

// AI模块路由
func AIRouter(r *gin.RouterGroup, authMiddleware gin.HandlerFunc, sessionHandler *session.Handler, fileHandler *fileController.Handler) {
	// 新接口：统一 JSON Body 契约
	r.Use(authMiddleware)
	r.GET("/sessions", sessionHandler.ListSessions)
	r.DELETE("/sessions/:session_id", sessionHandler.DeleteSession)
	r.PATCH("/sessions/:session_id/title", sessionHandler.RenameSession)
	r.GET("/sessions/:session_id/messages", sessionHandler.ListMessages)
	r.GET("/rag/docs", fileHandler.ListRAGDocs)
	r.DELETE("/rag/docs/:doc_id", fileHandler.DeleteRAGDoc)
	r.POST("/rag/upload", fileHandler.UploadRAGDoc)
	r.POST("/chat", sessionHandler.Chat)
	r.POST("/chat/stream", sessionHandler.ChatStream)
}

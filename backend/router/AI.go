package router

import (
	session "AIHelper/controller/session"

	"github.com/gin-gonic/gin"
)

// AI模块路由
func AIRouter(r *gin.RouterGroup, authMiddleware gin.HandlerFunc, handler *session.Handler) {
	// 新接口：统一 JSON Body 契约
	r.Use(authMiddleware)
	r.GET("/sessions", handler.ListSessions)
	r.DELETE("/sessions/:session_id", handler.DeleteSession)
	r.GET("/sessions/:session_id/messages", handler.ListMessages)
	r.POST("/chat", handler.Chat)
	r.POST("/chat/stream", handler.ChatStream)
}

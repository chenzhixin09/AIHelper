package router

import (
	session "AIHelper/controller/session"

	"github.com/gin-gonic/gin"
)

// AI模块路由
func AIRouter(r *gin.RouterGroup, authMiddleware gin.HandlerFunc, handler *session.Handler) {
	// 新接口：统一 JSON Body 契约
	r.Use(authMiddleware)
	r.POST("/chat", handler.Chat)
}

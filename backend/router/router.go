package router

import (
	fileController "AIHelper/controller/file"
	sessionController "AIHelper/controller/session"
	userController "AIHelper/controller/user"
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// NewRouter 创建gin引擎并创建分组
func NewRouter(userHandler *userController.Handler, authMiddleware gin.HandlerFunc, sessionHandler *sessionController.Handler, fileHandler *fileController.Handler) *gin.Engine {
	r := gin.Default()
	r.Use(cors.Default())
	apiGroup := r.Group("/api/v1")

	apiGroup.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})
	{
		AIRouter(apiGroup.Group("/AI"), authMiddleware, sessionHandler, fileHandler)
		UserRouter(apiGroup.Group("/user"), userHandler)
	}

	return r
}

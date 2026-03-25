package router

import (
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// 创建gin引擎并创建分组
func NewRouter() *gin.Engine {
	r := gin.Default()
	r.Use(cors.Default())
	apiGroup := r.Group("/api/v1")

	apiGroup.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})
	{
		AIRouter(apiGroup.Group("/AI"))
		UserRouter(apiGroup.Group("/user"))
	}

	return r
}

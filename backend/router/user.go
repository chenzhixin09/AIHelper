package router

import (
	user "AIHelper/controller/user"

	"github.com/gin-gonic/gin"
)

func UserRouter(r *gin.RouterGroup, handler *user.Handler) {
	r.POST("/register", handler.Register)
	r.POST("/login", handler.Login)
	r.POST("/refresh", handler.Refresh)
}

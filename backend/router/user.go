package router

import (
	user "AIHelper/controller/user"

	"github.com/gin-gonic/gin"
)

func UserRouter(r *gin.RouterGroup) {
	r.POST("/register", user.Register)
	r.POST("/login", user.Login)
	r.POST("/refresh", user.Refresh)
}

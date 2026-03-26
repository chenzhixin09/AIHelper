package middleware

import (
	"AIHelper/common"
	authService "AIHelper/service/auth"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const ContextUserIDKey = "auth_user_id"

// AuthMiddleware 统一校验 access token，并将 user_id 注入上下文。
func AuthMiddleware(authSvc *authService.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
			c.Abort()
			return
		}

		tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if tokenStr == "" {
			common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
			c.Abort()
			return
		}

		userID, _, err := authSvc.ParseAccessToken(tokenStr)
		if err != nil {
			common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
			c.Abort()
			return
		}

		c.Set(ContextUserIDKey, userID)
		c.Next()
	}
}

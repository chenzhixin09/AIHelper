package session

import (
	"AIHelper/common"
	"AIHelper/config"
	sessionService "AIHelper/service/session"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type ChatRequest struct {
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
	Message   string `json:"message"`
}

// Chat 接收参数，调用service，响应结果
func Chat(c *gin.Context) {
	var req ChatRequest
	var request string

	if c.Request.Method == http.MethodPost && strings.Contains(c.ContentType(), "application/json") {
		if err := c.ShouldBindJSON(&req); err != nil {
			common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
			return
		}
		request = req.Message
	}

	// 兼容旧参数 user_question（query/form），后续建议移除
	if request == "" {
		request = c.PostForm("user_question")
		if request == "" {
			request = c.Query("user_question")
		}
	}

	// 从 Authorization 解析 access_token 得到 user_id（不信任前端 user_id）
	authHeader := c.GetHeader("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
		return
	}
	tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if tokenStr == "" {
		common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
		return
	}

	cfg := config.LoadAuthConfig()

	type accessClaims struct {
		UserID   int64  `json:"uid"`
		Username string `json:"username"`
		TokenUse string `json:"token_use"`
		jwt.RegisteredClaims
	}

	var claims accessClaims
	parsedToken, err := jwt.ParseWithClaims(tokenStr, &claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(cfg.JWTSecret), nil
	})
	if err != nil || parsedToken == nil || !parsedToken.Valid || claims.TokenUse != "access" {
		common.Fail(c, http.StatusUnauthorized, 40103, "未登录或鉴权失败")
		return
	}
	userID := fmt.Sprintf("%d", claims.UserID)

	newSessionID, reply, err := sessionService.Chat(c.Request.Context(), userID, req.SessionID, request)
	if err != nil {
		if errors.Is(err, sessionService.ErrBadRequest) {
			common.Fail(c, http.StatusBadRequest, 40002, "message 不能为空")
			return
		}
		if errors.Is(err, sessionService.ErrUnauthorized) {
			common.Fail(c, http.StatusForbidden, 40301, "session 不属于当前用户")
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

package user

import (
	"AIHelper/common"
	"AIHelper/model"
	authService "AIHelper/service/auth"
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	authSvc *authService.Service
	timeout time.Duration
}

func NewHandler(authSvc *authService.Service, timeout time.Duration) *Handler {
	return &Handler{
		authSvc: authSvc,
		timeout: timeout,
	}
}

func (h *Handler) Login(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	timeoutCtx, timeoutCancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer timeoutCancel()

	resp, err := h.authSvc.Login(timeoutCtx, req)
	if err != nil {
		switch err {
		case authService.ErrInvalidCredentials:
			common.Fail(c, http.StatusUnauthorized, 40101, "用户名或密码错误")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		}
		return
	}

	common.Success(c, resp)
}

func (h *Handler) Register(c *gin.Context) {
	var req model.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	timeoutCtx, timeoutCancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer timeoutCancel()

	resp, err := h.authSvc.Register(timeoutCtx, req)
	if err != nil {
		switch err {
		case authService.ErrInvalidRegister:
			common.Fail(c, http.StatusBadRequest, 40003, "注册参数不合法（密码至少6位）")
		case authService.ErrUserExists:
			common.Fail(c, http.StatusConflict, 40901, "用户名已存在")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		}
		return
	}

	common.Success(c, resp)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req model.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, http.StatusBadRequest, 40001, "请求体格式错误")
		return
	}

	timeoutCtx, timeoutCancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer timeoutCancel()

	resp, err := h.authSvc.Refresh(timeoutCtx, req.RefreshToken)
	if err != nil {
		switch err {
		case authService.ErrInvalidToken:
			common.Fail(c, http.StatusUnauthorized, 40102, "refresh_token 无效或已过期")
		default:
			common.Fail(c, http.StatusInternalServerError, 50000, "服务繁忙，请稍后重试")
		}
		return
	}

	common.Success(c, resp)
}

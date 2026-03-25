package common

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data,omitempty"`
}

func JSON[T any](w http.ResponseWriter, statusCode int, code int, message string, data T) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)

	resp := Response[T]{
		Code:    code,
		Message: message,
		Data:    data,
	}

	_ = json.NewEncoder(w).Encode(resp)
}

func JSONGin[T any](c *gin.Context, statusCode int, code int, message string, data T) {
	c.JSON(statusCode, Response[T]{
		Code:    code,
		Message: message,
		Data:    data,
	})
}

func Success[T any](c *gin.Context, data T) {
	JSONGin(c, http.StatusOK, 0, "success", data)
}

func Fail(c *gin.Context, statusCode int, code int, message string) {
	JSONGin[any](c, statusCode, code, message, nil)
}

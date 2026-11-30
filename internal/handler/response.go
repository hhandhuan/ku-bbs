package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/service"
)

// JSONOk 返回标准格式的成功 JSON 响应。
func JSONOk(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data":    data,
	})
}

// JSONErr 将业务错误映射为对应的 HTTP 状态码和错误码后返回 JSON 响应。
func JSONErr(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	code := 50000
	msg := "服务端内部错误"

	switch {
	case errors.Is(err, service.ErrInvalidInput):
		status = http.StatusBadRequest
		code = 40001
		msg = err.Error()
	case errors.Is(err, service.ErrForbidden):
		status = http.StatusForbidden
		code = 40301
		msg = err.Error()
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
		code = 40401
		msg = err.Error()
	case errors.Is(err, service.ErrConflict), errors.Is(err, service.ErrInsufficientCoins):
		status = http.StatusConflict
		code = 40901
		msg = err.Error()
	}

	c.JSON(status, gin.H{
		"code":    code,
		"message": msg,
	})
}

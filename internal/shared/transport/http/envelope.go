package httptransport

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/errs"
)

type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Body    any    `json:"body"`
}

func OK(c *gin.Context, body any) {
	c.JSON(http.StatusOK, Envelope{Code: 0, Message: "ok", Body: body})
}

func Fail(c *gin.Context, status int, code int, message string, body any) {
	c.JSON(status, Envelope{Code: code, Message: message, Body: body})
}

func FailErr(c *gin.Context, err error) {
	var appErr *errs.AppError
	if errors.As(err, &appErr) {
		Fail(c, appErr.HTTPStatus, appErr.Code, appErr.Message, appErr.Body)
		return
	}
	rid, _ := c.Get(ContextRequestID)
	log.Printf("[error] requestId=%v %v", rid, err)
	Fail(c, http.StatusInternalServerError, errs.CodeInternal, "服务内部错误", nil)
}

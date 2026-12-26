package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/modules/iam/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// CaregiverHandler mounts the CAREGIVER /api/v1/caregiver/auth endpoints (public, no principal).
type CaregiverHandler struct {
	auth *application.CaregiverAuthService
}

func NewCaregiverHandler(auth *application.CaregiverAuthService) *CaregiverHandler {
	return &CaregiverHandler{auth: auth}
}

// RegisterPublic mounts the auth endpoints under /api/v1/caregiver/auth.
func (h *CaregiverHandler) RegisterPublic(g *gin.RouterGroup) {
	g.POST("/sms/send", h.smsSend)
	g.POST("/sms/verify", h.smsVerify)
	g.POST("/refresh", h.refresh)
}

func (h *CaregiverHandler) smsSend(c *gin.Context) {
	var in application.CaregiverSendSmsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.SendSmsCode(c.Request.Context(), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) smsVerify(c *gin.Context) {
	var in application.CaregiverSmsVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.VerifySmsCode(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) refresh(c *gin.Context) {
	var in application.RefreshInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.Refresh(c.Request.Context(), in.RefreshToken, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

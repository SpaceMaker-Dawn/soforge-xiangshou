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
	g.POST("/password/login", h.passwordLogin)
	g.POST("/activate", h.activate)
	g.POST("/password/reset", h.passwordReset)
}

// RegisterProtected mounts the caregiver logout under /api/v1/caregiver/auth (Auth + Casbin).
// It is registered on its own group because the public auth group has no principal middleware.
func (h *CaregiverHandler) RegisterProtected(g *gin.RouterGroup) {
	g.POST("/auth/logout", h.logout)
}

func (h *CaregiverHandler) passwordLogin(c *gin.Context) {
	var in application.CaregiverPasswordLoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.PasswordLogin(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) activate(c *gin.Context) {
	var in application.CaregiverActivateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.Activate(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) passwordReset(c *gin.Context) {
	var in application.CaregiverResetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := h.auth.ResetPassword(c.Request.Context(), in); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"reset": true})
}

func (h *CaregiverHandler) logout(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in struct {
		RefreshToken string `json:"refreshToken"`
		RevokeAll    bool   `json:"revokeAll"`
	}
	_ = c.ShouldBindJSON(&in)
	if err := h.auth.Logout(c.Request.Context(), p, in.RefreshToken, in.RevokeAll); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"loggedOut": true})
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

package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/modules/iam/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// CustomerHandler mounts the CUSTOMER /api/v1/app auth endpoints.
type CustomerHandler struct {
	auth *application.CustomerAuthService
}

func NewCustomerHandler(auth *application.CustomerAuthService) *CustomerHandler {
	return &CustomerHandler{auth: auth}
}

// RegisterPublic mounts public endpoints under /api/v1/app/auth.
func (h *CustomerHandler) RegisterPublic(g *gin.RouterGroup) {
	g.POST("/email/login", h.emailLogin)
	g.POST("/sms/send", h.smsSend)
	g.POST("/sms/verify", h.smsVerify)
	g.POST("/password/login", h.passwordLogin)
	g.POST("/password/reset", h.passwordReset)
	g.POST("/refresh", h.refresh)
}

// RegisterProtected mounts authenticated endpoints under /api/v1/app (Auth + Casbin role:customer).
func (h *CustomerHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/me", h.me)
	g.POST("/logout", h.logout)
}

func (h *CustomerHandler) logout(c *gin.Context) {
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

func (h *CustomerHandler) emailLogin(c *gin.Context) {
	var in application.CustomerEmailLoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.EmailLogin(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) smsSend(c *gin.Context) {
	var in application.CustomerSendSmsInput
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

func (h *CustomerHandler) smsVerify(c *gin.Context) {
	var in application.CustomerSmsVerifyInput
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

func (h *CustomerHandler) passwordLogin(c *gin.Context) {
	var in application.CustomerPasswordLoginInput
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

func (h *CustomerHandler) passwordReset(c *gin.Context) {
	var in application.CustomerPasswordResetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.ResetPassword(c.Request.Context(), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) refresh(c *gin.Context) {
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

func (h *CustomerHandler) me(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.auth.Me(c.Request.Context(), p)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"guard-care/internal/modules/iam/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	auth     *application.AuthService
	accounts *application.AccountService
}

func NewHandler(auth *application.AuthService, accounts *application.AccountService) *Handler {
	return &Handler{auth: auth, accounts: accounts}
}

func metaOf(c *gin.Context) application.RequestMeta {
	return application.RequestMeta{
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		RequestID: httptransport.RequestIDOf(c),
	}
}

// RegisterPublic mounts admin auth public endpoints under /api/v1/admin/auth.
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET("/captcha", h.captcha)
	g.POST("/login", h.login)
	g.POST("/mfa/verify", h.verifyMFA)
	g.POST("/refresh", h.refresh)
	g.POST("/password/forgot/send", h.forgotSend)
	g.POST("/password/forgot/verify", h.forgotVerify)
	g.POST("/password/forgot/reset", h.forgotReset)
}

// RegisterProtected mounts authenticated admin endpoints under /api/v1/admin.
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.POST("/auth/logout", h.logout)
	g.POST("/auth/password/change", h.changePassword)
	g.GET("/me", h.me)
	g.GET("/staff-users", h.listStaff)
	g.POST("/staff-users", h.createStaff)
	g.PATCH("/staff-users/:id/role", h.changeRole)
	g.PATCH("/staff-users/:id/status", h.changeStatus)
}

func (h *Handler) changeStatus(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.ChangeStatusInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.accounts.ChangeStatus(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) captcha(c *gin.Context) {
	res, err := h.auth.Captcha(c.Request.Context())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) login(c *gin.Context) {
	var in application.LoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.Login(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) verifyMFA(c *gin.Context) {
	var in application.MFAVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.VerifyMFA(c.Request.Context(), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) refresh(c *gin.Context) {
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

func (h *Handler) logout(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.LogoutInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := h.auth.Logout(c.Request.Context(), p, in.RefreshToken); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"loggedOut": true})
}

func (h *Handler) changePassword(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.ChangePasswordInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := h.auth.ChangePassword(c.Request.Context(), p, in, metaOf(c)); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"changed": true})
}

func (h *Handler) me(c *gin.Context) {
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

func (h *Handler) forgotSend(c *gin.Context) {
	var in application.ForgotSendInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.ForgotSend(c.Request.Context(), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) forgotVerify(c *gin.Context) {
	var in application.ForgotVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.auth.ForgotVerify(c.Request.Context(), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) forgotReset(c *gin.Context) {
	var in application.ForgotResetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := h.auth.ForgotReset(c.Request.Context(), in, metaOf(c)); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"reset": true})
}

func (h *Handler) listStaff(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	res, err := h.accounts.ListStaff(c.Request.Context(), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) createStaff(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.CreateStaffInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.accounts.CreateStaff(c.Request.Context(), p, in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) changeRole(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.ChangeRoleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.accounts.ChangeRole(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

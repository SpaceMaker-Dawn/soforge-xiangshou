package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// AdminCredentialHandler mounts the console-side caregiver slice (档案详情 / 证照补录 / 资质人审).
// It is separate from Handler because the admin use case carries its own ports (audit + cipher);
// the county DataScope is resolved from the session inside the service, never from a query field.
type AdminCredentialHandler struct {
	svc *caregiverapp.AdminCaregiverService
}

func NewAdminCredentialHandler(svc *caregiverapp.AdminCaregiverService) *AdminCredentialHandler {
	return &AdminCredentialHandler{svc: svc}
}

// RegisterProtected mounts the routes under the already-authenticated /api/v1/admin group
// (Auth → Casbin; config/casbin/policy.csv lines 6, 45, 46 cover these three paths).
func (h *AdminCredentialHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/caregivers/:id", h.detail)
	g.POST("/caregivers/:id/credentials", h.registerCredential)
	g.POST("/caregivers/:id/credentials/:credentialId/verify", h.verifyCredential)
}

func (h *AdminCredentialHandler) detail(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.Detail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminCredentialHandler) registerCredential(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.AdminCredentialInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RegisterCredential(c.Request.Context(), p, c.Param("id"), in,
		caregiverapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)})
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminCredentialHandler) verifyCredential(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.CredentialVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.VerifyCredential(c.Request.Context(), p, c.Param("id"), c.Param("credentialId"), in,
		caregiverapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)})
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

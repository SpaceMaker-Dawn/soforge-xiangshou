package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	complianceapp "guard-care/internal/modules/compliance/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// CustomerHandler mounts the CUSTOMER app compliance/contract endpoints under /api/v1/app
// (/compliance/consents/current, /compliance/consents, /contracts/preview, /contracts/sign).
type CustomerHandler struct {
	svc *complianceapp.CustomerComplianceService
}

func NewCustomerHandler(svc *complianceapp.CustomerComplianceService) *CustomerHandler {
	return &CustomerHandler{svc: svc}
}

func (h *CustomerHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/compliance/consents/current", h.current)
	g.POST("/compliance/consents", h.recordConsent)
	g.GET("/contracts/preview", h.preview)
	g.POST("/contracts/sign", h.sign)
}
// RegisterMiniAlias mounts the customer compliance endpoints under /api/v1/mini (契约 §2.3 的
// /mini/compliance/* 与 /mini/contracts/* 与 /app 同口径、同一实现).
func (h *CustomerHandler) RegisterMiniAlias(g *gin.RouterGroup) {
	g.GET("/compliance/consents/current", h.current)
	g.POST("/compliance/consents", h.recordConsent)
	g.GET("/contracts/preview", h.preview)
	g.POST("/contracts/sign", h.sign)
}

func (h *CustomerHandler) current(c *gin.Context) {
	res, err := h.svc.Current(c.Request.Context())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) recordConsent(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in complianceapp.ConsentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RecordConsent(c.Request.Context(), p, in, c.ClientIP())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) preview(c *gin.Context) {
	res, err := h.svc.Preview(c.Request.Context(), c.Query("skuCode"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) sign(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in complianceapp.ContractSignInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Sign(c.Request.Context(), p, in, c.ClientIP())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

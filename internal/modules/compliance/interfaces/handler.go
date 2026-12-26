package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	complianceapp "guard-care/internal/modules/compliance/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	svc *complianceapp.Service
}

func NewHandler(svc *complianceapp.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/contracts/templates", h.list)
	g.GET("/contracts/templates/:id", h.detail)
	g.POST("/contracts/templates", h.create)
	g.PUT("/contracts/templates/:id", h.update)
	g.POST("/contracts/templates/:id/publish", h.publish)
}

func (h *Handler) meta(c *gin.Context) complianceapp.RequestMeta {
	return complianceapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *Handler) principal(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

func (h *Handler) list(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.List(c.Request.Context(), p, c.Query("code"), c.Query("status"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) detail(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.Detail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) create(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in complianceapp.TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), p, in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) update(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in complianceapp.TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) publish(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.Publish(c.Request.Context(), p, c.Param("id"), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/modules/patient/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// Handler mounts the /api/v1/app/patients* endpoints (docs/API契约与接口清单.md §2.3.1).
type Handler struct {
	svc *application.Service
}

func NewHandler(svc *application.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/patients", h.list)
	g.POST("/patients", h.create)
	g.GET("/patients/:id", h.detail)
	g.PATCH("/patients/:id", h.update)
	g.DELETE("/patients/:id", h.remove)
	g.PUT("/patients/:id/default", h.setDefault)
	g.POST("/patients/:id/sensitive/sms", h.sensitiveSms)
	g.POST("/patients/:id/sensitive/reveal", h.revealSensitive)
	g.PUT("/patients/:id/sensitive", h.updateSensitive)
	g.POST("/patients/:id/invitations", h.createInvitation)
	g.POST("/patients/invitations/:code/accept", h.acceptInvitation)
	g.GET("/patients/:id/members", h.members)
	g.DELETE("/patients/:id/members/:memberId", h.removeMember)
	g.POST("/patients/:id/leave", h.leave)
}
// RegisterMiniAlias mounts the patient archive endpoints under /api/v1/mini (契约 §2.3.1 与
// /app/patients* 同口径、同一实现) so the mini program can share the customer session.
func (h *Handler) RegisterMiniAlias(g *gin.RouterGroup) {
	g.GET("/patients", h.list)
	g.POST("/patients", h.create)
	g.GET("/patients/:id", h.detail)
	g.PATCH("/patients/:id", h.update)
	g.DELETE("/patients/:id", h.remove)
	g.PUT("/patients/:id/default", h.setDefault)
	g.POST("/patients/:id/sensitive/sms", h.sensitiveSms)
	g.POST("/patients/:id/sensitive/reveal", h.revealSensitive)
	g.PUT("/patients/:id/sensitive", h.updateSensitive)
	g.POST("/patients/:id/invitations", h.createInvitation)
	g.POST("/patients/invitations/:code/accept", h.acceptInvitation)
	g.GET("/patients/:id/members", h.members)
	g.DELETE("/patients/:id/members/:memberId", h.removeMember)
	g.POST("/patients/:id/leave", h.leave)
}

func metaOf(c *gin.Context) application.RequestMeta {
	return application.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *Handler) list(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.List(c.Request.Context(), p)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) create(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.CreatePatientInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), p, in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) detail(c *gin.Context) {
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

func (h *Handler) update(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.UpdatePatientInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) remove(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), p, c.Param("id"), metaOf(c)); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"deleted": true})
}

func (h *Handler) setDefault(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.SetDefault(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) sensitiveSms(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.SensitiveSmsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.SendSensitiveSms(c.Request.Context(), p, c.Param("id"), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) revealSensitive(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.RevealInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RevealSensitive(c.Request.Context(), p, c.Param("id"), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) updateSensitive(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.SensitiveUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.UpdateSensitive(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) createInvitation(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.CreateInvitation(c.Request.Context(), p, c.Param("id"), metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) acceptInvitation(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in application.AcceptInvitationInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.AcceptInvitation(c.Request.Context(), p, c.Param("code"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) members(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.Members(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) removeMember(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	if err := h.svc.RemoveMember(c.Request.Context(), p, c.Param("id"), c.Param("memberId"), metaOf(c)); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"removed": true})
}

func (h *Handler) leave(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	if err := h.svc.Leave(c.Request.Context(), p, c.Param("id"), metaOf(c)); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"left": true})
}

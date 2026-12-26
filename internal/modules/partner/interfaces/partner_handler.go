package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	partnerapp "guard-care/internal/modules/partner/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type PartnerHandler struct {
	svc *partnerapp.PartnerService
}

func NewPartnerHandler(svc *partnerapp.PartnerService) *PartnerHandler {
	return &PartnerHandler{svc: svc}
}

func (h *PartnerHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/partners", h.list)
	g.POST("/partners", h.create)
	g.GET("/partners/:id", h.detail)
	g.PUT("/partners/:id", h.update)
	g.POST("/partners/:id/licenses", h.registerLicense)
	g.POST("/partners/:id/licenses/:licenseId/verify", h.verifyLicense)
	g.POST("/partners/:id/suspend", h.suspend)
	g.POST("/partners/:id/vehicles", h.upsertVehicle)
	g.POST("/partners/:id/drivers", h.upsertDriver)
}

func partnerMeta(c *gin.Context) partnerapp.RequestMeta {
	return partnerapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func partnerPrincipal(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

func (h *PartnerHandler) list(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	warning := c.Query("warning") == "1" || c.Query("warning") == "true"
	res, err := h.svc.List(c.Request.Context(), p, c.Query("countyId"), c.Query("type"), c.Query("status"), warning, c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) create(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.PartnerInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), p, in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) detail(c *gin.Context) {
	p, ok := partnerPrincipal(c)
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

func (h *PartnerHandler) update(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.PartnerInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), p, c.Param("id"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) registerLicense(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.LicenseInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RegisterLicense(c.Request.Context(), p, c.Param("id"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) verifyLicense(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.LicenseVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.VerifyLicense(c.Request.Context(), p, c.Param("id"), c.Param("licenseId"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) suspend(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.PartnerSuspendInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Suspend(c.Request.Context(), p, c.Param("id"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) upsertVehicle(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.VehicleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.UpsertVehicle(c.Request.Context(), p, c.Param("id"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PartnerHandler) upsertDriver(c *gin.Context) {
	p, ok := partnerPrincipal(c)
	if !ok {
		return
	}
	var in partnerapp.DriverInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.UpsertDriver(c.Request.Context(), p, c.Param("id"), in, partnerMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

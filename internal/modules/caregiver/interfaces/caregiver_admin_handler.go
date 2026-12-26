package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	caregiverinfra "guard-care/internal/modules/caregiver/infrastructure"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type CaregiverAdminHandler struct {
	svc      *caregiverapp.CaregiverAdminService
	expiring *caregiverinfra.ExpiringService
}

func NewCaregiverAdminHandler(svc *caregiverapp.CaregiverAdminService, expiring *caregiverinfra.ExpiringService) *CaregiverAdminHandler {
	return &CaregiverAdminHandler{svc: svc, expiring: expiring}
}

func (h *CaregiverAdminHandler) RegisterProtected(g *gin.RouterGroup) {
	g.POST("/caregivers", h.create)
	g.POST("/caregivers/:id/verify", h.verify)
	g.POST("/caregivers/:id/suspend", h.suspend)
	g.GET("/compliance/expiring", h.expiringList)
}

func adminMeta(c *gin.Context) caregiverapp.RequestMeta {
	return caregiverapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *CaregiverAdminHandler) create(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.CaregiverCreateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), p, in, adminMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverAdminHandler) verify(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.CaregiverVerifyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Verify(c.Request.Context(), p, c.Param("id"), in, adminMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverAdminHandler) suspend(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.CaregiverSuspendInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Suspend(c.Request.Context(), p, c.Param("id"), in, adminMeta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverAdminHandler) expiringList(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	scope, err := httptransport.ResolveCountyScope(p, c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	items, err := h.expiring.List(c.Request.Context(), scope, c.Query("source"), days)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, map[string]any{"items": items})
}

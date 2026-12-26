package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	partnerapp "guard-care/internal/modules/partner/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// Handler mounts the partner-side master data of the console. Only the hospital slice is implemented
// in this stage; partner_orgs and the rest of §2.7.3 stay unmounted until that slice lands.
type Handler struct {
	hospitals *partnerapp.HospitalService
}

func NewHandler(hospitals *partnerapp.HospitalService) *Handler { return &Handler{hospitals: hospitals} }

// RegisterProtected mounts the hospital master data under the already-authenticated /api/v1/admin
// group (Auth → Casbin; county DataScope is resolved per request inside the service).
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/hospitals", h.list)
	g.GET("/hospitals/:id", h.detail)
	g.POST("/hospitals", h.create)
	g.PUT("/hospitals/:id", h.update)
}

func (h *Handler) meta(c *gin.Context) partnerapp.RequestMeta {
	return partnerapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *Handler) list(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	countyID, err := httptransport.ResolveCountyScope(p, c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.hospitals.List(c.Request.Context(), countyID, c.Query("status"), c.Query("cursor"), limit)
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
	countyID, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	row, err := h.hospitals.Detail(c.Request.Context(), countyID, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, row)
}

func (h *Handler) create(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in partnerapp.HospitalInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	row, err := h.hospitals.Create(c.Request.Context(), p, in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, row)
}

func (h *Handler) update(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in partnerapp.HospitalInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	row, err := h.hospitals.Update(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, row)
}

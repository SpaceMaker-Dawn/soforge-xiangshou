package interfaces

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	orderapp "guard-care/internal/modules/order/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	query         *orderapp.QueryService
	dispatch      *orderapp.DispatchService
	incident      *orderapp.IncidentService
	adminIncident *orderapp.AdminIncidentService
}

func NewHandler(query *orderapp.QueryService, dispatch *orderapp.DispatchService, incident *orderapp.IncidentService) *Handler {
	return &Handler{query: query, dispatch: dispatch, incident: incident}
}

func (h *Handler) SetAdminIncident(svc *orderapp.AdminIncidentService) { h.adminIncident = svc }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/orders", h.list)
	g.GET("/orders/:id", h.detail)
	g.GET("/orders/:id/status-logs", h.statusLogs)
	g.POST("/orders/:id/assign", h.assign)
	g.POST("/orders/:id/reassign", h.reassign)
	g.POST("/orders/:id/force-complete", h.forceComplete)
	g.POST("/orders/:id/incidents", h.reportIncident)
	if h.adminIncident != nil {
		g.GET("/incidents", h.listIncidents)
		g.GET("/incidents/:id", h.incidentDetail)
		g.POST("/incidents/:id/investigate", h.investigateIncident)
		g.POST("/incidents/:id/close", h.closeIncident)
	}
}

func (h *Handler) listIncidents(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.adminIncident.List(c.Request.Context(), p, orderapp.IncidentAdminFilter{
		CountyID: c.Query("countyId"), Status: c.Query("status"), Severity: c.Query("severity"),
		OrderID: c.Query("orderId"), Cursor: c.Query("cursor"), Limit: limit,
	})
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) incidentDetail(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.adminIncident.Detail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) investigateIncident(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	_ = c.ShouldBindJSON(&in)
	res, err := h.adminIncident.Investigate(c.Request.Context(), p, c.Param("id"), in.Note, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) closeIncident(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.IncidentCloseInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.adminIncident.Close(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func metaOf(c *gin.Context) orderapp.RequestMeta {
	return orderapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func principalOrFail(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return httptransport.Principal{}, false
	}
	return p, true
}

func (h *Handler) list(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	overdueRaw := strings.ToLower(strings.TrimSpace(c.Query("overdue")))
	in := orderapp.ListInput{
		CountyID: c.Query("countyId"),
		Status:   c.Query("status"),
		Cursor:   c.Query("cursor"),
		Limit:    limit,
		Overdue:  overdueRaw == "1" || overdueRaw == "true",
	}
	res, err := h.query.List(c.Request.Context(), p, in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) detail(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.query.Detail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) statusLogs(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.query.StatusLogs(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) assign(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.AssignInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.dispatch.Assign(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) reassign(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.ReassignInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.dispatch.Reassign(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) reportIncident(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.IncidentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.incident.Create(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) forceComplete(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.ForceCompleteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.dispatch.ForceComplete(c.Request.Context(), p, c.Param("id"), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

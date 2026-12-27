package interfaces

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	orderapp "guard-care/internal/modules/order/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// CaregiverHandler mounts the CAREGIVER (/api/v1/caregiver) offer and task endpoints.
// The route group must already carry Auth(aud=caregiver) + Casbin(role:caregiver).
type CaregiverHandler struct {
	svc    *orderapp.CaregiverService
	fulfil *orderapp.CaregiverFulfillmentService
}

func NewCaregiverHandler(svc *orderapp.CaregiverService, fulfil *orderapp.CaregiverFulfillmentService) *CaregiverHandler {
	return &CaregiverHandler{svc: svc, fulfil: fulfil}
}

// RegisterProtected mounts the offer/task routes under /api/v1/caregiver.
func (h *CaregiverHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/offers", h.listOffers)
	g.POST("/offers/:id/accept", h.accept)
	g.POST("/offers/:id/reject", h.reject)
	g.GET("/orders", h.listTasks)
	g.GET("/orders/:id", h.taskDetail)
}

func (h *CaregiverHandler) meta(c *gin.Context) orderapp.RequestMeta {
	return orderapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *CaregiverHandler) listOffers(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.svc.ListOffers(c.Request.Context(), p, c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) accept(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.svc.AcceptOffer(c.Request.Context(), p, c.Param("id"), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) reject(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.RejectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RejectOffer(c.Request.Context(), p, c.Param("id"), strings.TrimSpace(in.Reason), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) listTasks(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	res, err := h.svc.ListTasks(c.Request.Context(), p, c.Query("status"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) taskDetail(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.svc.TaskDetail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// --- 履约写面（B 段：签到 / 任务项 / 交接单 / 异常 / 定位）---

// RegisterFulfillment mounts the write endpoints under the same /api/v1/caregiver group.
func (h *CaregiverHandler) RegisterFulfillment(g *gin.RouterGroup) {
	g.POST("/orders/:id/checkin", h.checkin)
	g.POST("/orders/:id/tasks/:taskId", h.updateTaskItem)
	g.POST("/orders/:id/records", h.submitHandover)
	g.POST("/orders/:id/records/note", h.updateServiceNote)
	g.POST("/orders/:id/incidents", h.reportIncident)
	g.POST("/orders/:id/locations", h.submitLocations)
}

func (h *CaregiverHandler) checkin(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.CheckinInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.Checkin(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) updateTaskItem(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.TaskItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.UpdateTaskItem(c.Request.Context(), p, c.Param("id"), c.Param("taskId"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) updateServiceNote(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.ServiceNoteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.UpdateServiceNote(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// submitHandover is idempotent: the replayed body is the stored CaregiverTask JSON, byte for byte.
func (h *CaregiverHandler) submitHandover(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	var in orderapp.HandoverInput
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.SubmitHandover(c.Request.Context(), p, c.Param("id"),
		c.GetHeader("Idempotency-Key"), requestHash(raw), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) reportIncident(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.IncidentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.ReportIncident(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CaregiverHandler) submitLocations(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.LocationBatchInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.fulfil.SubmitLocations(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

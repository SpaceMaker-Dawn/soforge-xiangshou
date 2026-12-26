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

// CaregiverHandler mounts the CAREGIVER (/api/v1/caregiver) offer and task endpoints.
// The route group must already carry Auth(aud=caregiver) + Casbin(role:caregiver).
type CaregiverHandler struct {
	svc *orderapp.CaregiverService
}

func NewCaregiverHandler(svc *orderapp.CaregiverService) *CaregiverHandler {
	return &CaregiverHandler{svc: svc}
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

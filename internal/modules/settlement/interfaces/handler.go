package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	settlementapp "guard-care/internal/modules/settlement/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	svc *settlementapp.Service
}

func NewHandler(svc *settlementapp.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/settlements", h.listBatches)
	g.GET("/settlements/batches/:id", h.batchDetail)
	g.POST("/settlements/batches", h.createBatch)
	g.POST("/settlements/batches/:id/confirm-paid", h.confirmPaid)
	g.GET("/settlements/earnings", h.listEarnings)
}

func (h *Handler) meta(c *gin.Context) settlementapp.RequestMeta {
	return settlementapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *Handler) principal(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

func (h *Handler) listBatches(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.svc.ListBatches(c.Request.Context(), p, c.Query("countyId"), c.Query("status"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) batchDetail(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.GetBatch(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) createBatch(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in settlementapp.CreateBatchInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.CreateBatch(c.Request.Context(), p, in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) confirmPaid(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in settlementapp.ConfirmPaidInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.ConfirmPaid(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) listEarnings(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	from, _ := strconv.ParseInt(c.Query("from"), 10, 64)
	to, _ := strconv.ParseInt(c.Query("to"), 10, 64)
	res, err := h.svc.ListEarnings(c.Request.Context(), p, c.Query("countyId"), c.Query("status"), c.Query("caregiverId"), from, to, c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

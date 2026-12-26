package interfaces

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	orderapp "guard-care/internal/modules/order/application"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

// CustomerHandler mounts the CUSTOMER /api/v1/app order endpoints.
type CustomerHandler struct {
	svc *orderapp.CustomerService
}

func NewCustomerHandler(svc *orderapp.CustomerService) *CustomerHandler {
	return &CustomerHandler{svc: svc}
}

// RegisterProtected mounts /orders* under /api/v1/app (Auth + Casbin role:customer).
func (h *CustomerHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/orders", h.list)
	g.GET("/orders/:id", h.detail)
	g.POST("/orders", h.create)
	g.POST("/orders/:id/confirm", h.confirm)
	g.POST("/orders/:id/reviews", h.review)
}

// requestHash is the request fingerprint stored with an Idempotency-Key; the algorithm lives in
// the shared kernel so every write surface fingerprints identically.
func requestHash(raw []byte) string { return idem.Hash(raw) }

func (h *CustomerHandler) list(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	res, err := h.svc.ListOrders(c.Request.Context(), p, c.Query("status"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) detail(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.svc.OrderDetail(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) create(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	var in orderapp.CreateCustomerOrderInput
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.CreateOrder(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), requestHash(raw), in, metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) confirm(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	raw, _ := c.GetRawData()
	res, err := h.svc.ConfirmOrder(c.Request.Context(), p, c.Param("id"), c.GetHeader("Idempotency-Key"), requestHash(raw), metaOf(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *CustomerHandler) review(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in orderapp.ReviewInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.ReviewOrder(c.Request.Context(), p, c.Param("id"), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

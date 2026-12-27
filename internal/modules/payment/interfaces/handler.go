package interfaces

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	paymentapp "guard-care/internal/modules/payment/application"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

type AdminHandler struct {
	svc *paymentapp.Service
}

func NewAdminHandler(svc *paymentapp.Service) *AdminHandler { return &AdminHandler{svc: svc} }

func (h *AdminHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/payment-channels", h.listChannels)
	g.GET("/payment-channels/:channel", h.getChannel)
	g.PUT("/payment-channels/:channel", h.saveChannel)
	g.POST("/payment-channels/:channel/validate", h.validateChannel)
	g.POST("/orders/:id/refund", h.refund)
	g.GET("/refunds", h.listRefunds)
	g.GET("/refunds/:id", h.getRefund)
	g.GET("/payments/reconciliation", h.listRecon)
	g.GET("/payments/reconciliation/:id", h.getRecon)
	g.POST("/payments/reconciliation/run", h.runRecon)
}

func (h *AdminHandler) meta(c *gin.Context) paymentapp.RequestMeta {
	return paymentapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *AdminHandler) principal(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

func (h *AdminHandler) listChannels(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.ListChannels(c.Request.Context(), p)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) getChannel(c *gin.Context) {
	if _, ok := h.principal(c); !ok {
		return
	}
	res, err := h.svc.GetChannel(c.Request.Context(), c.Param("channel"), c.Query("env"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) saveChannel(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in paymentapp.ChannelUpdateInput
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.SaveChannel(c.Request.Context(), p, c.Param("channel"), in,
		c.GetHeader("Idempotency-Key"), idem.Hash(raw), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) validateChannel(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in struct {
		Env string `json:"env"`
	}
	_ = c.ShouldBindJSON(&in)
	checks, err := h.svc.ValidateChannel(c.Request.Context(), p, c.Param("channel"), in.Env, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, map[string]any{"checks": checks})
}

func (h *AdminHandler) refund(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in paymentapp.RefundInput
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Refund(c.Request.Context(), p, c.Param("id"), in,
		c.GetHeader("Idempotency-Key"), idem.Hash(raw), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) listRefunds(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.svc.ListRefunds(c.Request.Context(), p, c.Query("status"), c.Query("orderId"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) getRefund(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.GetRefund(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) listRecon(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	from, _ := strconv.ParseInt(c.Query("from"), 10, 64)
	to, _ := strconv.ParseInt(c.Query("to"), 10, 64)
	res, err := h.svc.ListRecon(c.Request.Context(), p, c.Query("channel"), c.Query("date"), from, to, limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) getRecon(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.GetRecon(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AdminHandler) runRecon(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in struct {
		BillDate string `json:"billDate"`
		Channel  string `json:"channel"`
	}
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.RunRecon(c.Request.Context(), p, in.BillDate, in.Channel,
		c.GetHeader("Idempotency-Key"), idem.Hash(raw), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// AppHandler mounts POST /api/v1/app/orders/:id/payments on the customer group.
type AppHandler struct {
	svc *paymentapp.Service
}

func NewAppHandler(svc *paymentapp.Service) *AppHandler { return &AppHandler{svc: svc} }

func (h *AppHandler) RegisterProtected(g *gin.RouterGroup) {
	g.POST("/orders/:id/payments", h.createPayment)
	g.GET("/orders/:id/payments", h.paymentStatus)
}

// RegisterMiniAlias mounts the payment endpoints under /api/v1/mini (契约 §2.5 /mini/orders/:id/payments).
func (h *AppHandler) RegisterMiniAlias(g *gin.RouterGroup) {
	g.POST("/orders/:id/payments", h.createPayment)
	g.GET("/orders/:id/payments", h.paymentStatus)
}

func (h *AppHandler) paymentStatus(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.PaymentStatus(c.Request.Context(), p, c.Param("id"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *AppHandler) createPayment(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in struct {
		Channel   string `json:"channel"`
		TradeType string `json:"tradeType"`
	}
	raw, err := c.GetRawData()
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.CreateAppPayment(c.Request.Context(), p, c.Param("id"), in.Channel, in.TradeType,
		c.GetHeader("Idempotency-Key"), idem.Hash(raw))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// WebhookHandler is mounted on the public /api/v1/webhooks group (no JWT/Casbin; HMAC verified).
type WebhookHandler struct {
	svc *paymentapp.Service
}

func NewWebhookHandler(svc *paymentapp.Service) *WebhookHandler { return &WebhookHandler{svc: svc} }

func (h *WebhookHandler) RegisterPublic(g *gin.RouterGroup) {
	g.POST("/wechat-pay", h.handleWechat)
	g.POST("/alipay", h.handleAlipay)
}

func (h *WebhookHandler) readBody(c *gin.Context) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return nil, false
	}
	return body, true
}

func (h *WebhookHandler) handleWechat(c *gin.Context) {
	body, ok := h.readBody(c)
	if !ok {
		return
	}
	sig := c.GetHeader("X-GC-Signature")
	if sig == "" {
		sig = c.GetHeader("Wechatpay-Signature")
	}
	if err := h.svc.HandleWebhook(c.Request.Context(), "WECHAT", body, sig); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	c.JSON(http.StatusOK, map[string]any{"code": "SUCCESS", "message": "成功"})
}

func (h *WebhookHandler) handleAlipay(c *gin.Context) {
	body, ok := h.readBody(c)
	if !ok {
		return
	}
	sig := c.GetHeader("X-GC-Signature")
	if sig == "" {
		sig = c.PostForm("sign")
	}
	if err := h.svc.HandleWebhook(c.Request.Context(), "ALIPAY", body, sig); err != nil {
		httptransport.FailErr(c, err)
		return
	}
	c.String(http.StatusOK, "success")
}

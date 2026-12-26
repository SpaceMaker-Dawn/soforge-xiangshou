package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	catalogapp "guard-care/internal/modules/catalog/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type PriceBookHandler struct {
	svc *catalogapp.PriceBookService
}

func NewPriceBookHandler(svc *catalogapp.PriceBookService) *PriceBookHandler {
	return &PriceBookHandler{svc: svc}
}

func (h *PriceBookHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/price-books", h.list)
	g.GET("/price-books/:id", h.detail)
	g.POST("/price-books", h.create)
	g.PUT("/price-books/:id", h.update)
	g.POST("/price-books/:id/publish", h.publish)
}

func (h *PriceBookHandler) meta(c *gin.Context) catalogapp.RequestMeta {
	return catalogapp.RequestMeta{IP: c.ClientIP(), RequestID: httptransport.RequestIDOf(c)}
}

func (h *PriceBookHandler) principal(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

func (h *PriceBookHandler) list(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.svc.List(c.Request.Context(), p, c.Query("countyId"), c.Query("status"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PriceBookHandler) detail(c *gin.Context) {
	p, ok := h.principal(c)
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

func (h *PriceBookHandler) create(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in catalogapp.PriceBookInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), p, in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PriceBookHandler) update(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	var in catalogapp.PriceBookInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), p, c.Param("id"), in, h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *PriceBookHandler) publish(c *gin.Context) {
	p, ok := h.principal(c)
	if !ok {
		return
	}
	res, err := h.svc.Publish(c.Request.Context(), p, c.Param("id"), h.meta(c))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

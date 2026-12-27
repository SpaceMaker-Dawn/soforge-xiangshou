package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	catalogapp "guard-care/internal/modules/catalog/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type QuoteHandler struct {
	svc *catalogapp.QuoteService
}

func NewQuoteHandler(svc *catalogapp.QuoteService) *QuoteHandler {
	return &QuoteHandler{svc: svc}
}

// RegisterProtected mounts the customer quote endpoint under /api/v1/app (Auth + Casbin role:customer).
func (h *QuoteHandler) RegisterProtected(g *gin.RouterGroup) {
	g.POST("/quotes", h.createQuote)
}

// RegisterMiniAlias mounts the quote endpoint under /api/v1/mini (契约 §2.2 POST /mini/quotes).
func (h *QuoteHandler) RegisterMiniAlias(g *gin.RouterGroup) {
	g.POST("/quotes", h.createQuote)
}

func (h *QuoteHandler) createQuote(c *gin.Context) {
	var in catalogapp.QuoteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

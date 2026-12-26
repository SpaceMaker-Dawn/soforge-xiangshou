package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	analyticsapp "guard-care/internal/modules/analytics/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	svc *analyticsapp.Service
}

func NewHandler(svc *analyticsapp.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/dashboard/overview", h.overview)
}

func (h *Handler) overview(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	countyScope, err := httptransport.ResolveCountyScope(p, c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	out, err := h.svc.Overview(c.Request.Context(), countyScope, c.Query("date"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, out)
}

package interfaces

import (
	"fmt"

	"github.com/gin-gonic/gin"

	catalogapp "guard-care/internal/modules/catalog/application"
	httptransport "guard-care/internal/shared/transport/http"
)

type MetaHandler struct {
	svc *catalogapp.MetaService
}

func NewMetaHandler(svc *catalogapp.MetaService) *MetaHandler {
	return &MetaHandler{svc: svc}
}

// RegisterPublic mounts the public meta endpoints on /api/v1 (no auth / no Casbin).
func (h *MetaHandler) RegisterPublic(g *gin.RouterGroup) {
	g.GET("/meta/config", h.config)
}

func (h *MetaHandler) config(c *gin.Context) {
	cfg, err := h.svc.Config(c.Request.Context())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	c.Header("Cache-Control", fmt.Sprintf("public, max-age=%d", cfg.CacheTTLSeconds))
	httptransport.OK(c, cfg)
}

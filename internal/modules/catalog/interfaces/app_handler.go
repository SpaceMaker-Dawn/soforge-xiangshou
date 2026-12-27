package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	catalogapp "guard-care/internal/modules/catalog/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// AppHandler mounts the CUSTOMER app catalog endpoints under /api/v1/app/catalog:
// GET /catalog/counties, GET /catalog/hospitals?countyId=, GET /catalog/skus?countyId=.
// The same CatalogService backs /api/v1/mini/catalog/* when the mini program lands.
type AppHandler struct {
	catalog *catalogapp.CatalogService
	meta    *catalogapp.MetaService
}

func NewAppHandler(catalog *catalogapp.CatalogService, meta *catalogapp.MetaService) *AppHandler {
	return &AppHandler{catalog: catalog, meta: meta}
}

func (h *AppHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/catalog/counties", h.counties)
	g.GET("/catalog/hospitals", h.hospitals)
	g.GET("/catalog/skus", h.skus)
}

// RegisterProtectedSameAsApp mounts the same read-only handlers under /api/v1/mini so the mini
// program contract (§2.3) and the app contract stay one implementation.
func (h *AppHandler) RegisterProtectedSameAsApp(g *gin.RouterGroup) {
	g.GET("/catalog/counties", h.counties)
	g.GET("/catalog/hospitals", h.hospitals)
	g.GET("/catalog/skus", h.skus)
}

func (h *AppHandler) counties(c *gin.Context) {
	res, err := h.meta.Config(c.Request.Context())
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"items": res.Counties})
}

func (h *AppHandler) hospitals(c *gin.Context) {
	items, err := h.catalog.Hospitals(c.Request.Context(), c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"items": items})
}

func (h *AppHandler) skus(c *gin.Context) {
	items, err := h.catalog.Skus(c.Request.Context(), c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, gin.H{"items": items})
}

var _ = errs.CodeNotFound
var _ = http.StatusOK

package interfaces

import (
	"github.com/gin-gonic/gin"

	orderapp "guard-care/internal/modules/order/application"
	httptransport "guard-care/internal/shared/transport/http"
)

// CaregiverEarningHandler mounts GET /api/v1/caregiver/earnings. It is kept out of CaregiverHandler so
// the offer/task constructor stays unchanged; the route group already carries
// Auth(aud=caregiver) + Casbin(role:caregiver).
type CaregiverEarningHandler struct {
	svc *orderapp.CaregiverEarningService
}

func NewCaregiverEarningHandler(svc *orderapp.CaregiverEarningService) *CaregiverEarningHandler {
	return &CaregiverEarningHandler{svc: svc}
}

func (h *CaregiverEarningHandler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/earnings", h.list)
}

func (h *CaregiverEarningHandler) list(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	res, err := h.svc.List(c.Request.Context(), p, c.Query("period"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	// ApiEnvelope<List<EarningItem>>: an empty month must serialize as [], not null.
	if res == nil {
		res = []orderapp.SelfEarning{}
	}
	httptransport.OK(c, res)
}

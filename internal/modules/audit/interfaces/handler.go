package interfaces

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	auditapp "guard-care/internal/modules/audit/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	svc *auditapp.Service
}

func NewHandler(svc *auditapp.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/audit-logs", h.list)
}

type logItem struct {
	ID         string          `json:"id"`
	CreatedAt  int64           `json:"createdAt"`
	ActorType  string          `json:"actorType"`
	ActorID    string          `json:"actorId"`
	ActorName  string          `json:"actorName"`
	Action     string          `json:"action"`
	Resource   string          `json:"resource"`
	ResourceID string          `json:"resourceId"`
	CountyID   string          `json:"countyId"`
	RequestID  string          `json:"requestId"`
	IP         string          `json:"ip"`
	Detail     json.RawMessage `json:"detail"`
}

func (h *Handler) list(c *gin.Context) {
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
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	items, nextCursor, hasMore, err := h.svc.List(c.Request.Context(), countyScope, c.Query("actorType"), c.Query("cursor"), limit)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	out := make([]logItem, 0, len(items))
	for _, it := range items {
		detail := json.RawMessage(it.DetailJSON)
		if len(detail) == 0 || !json.Valid(detail) {
			detail = json.RawMessage("{}")
		}
		out = append(out, logItem{
			ID: it.ID, CreatedAt: it.CreatedAt, ActorType: it.ActorType, ActorID: it.ActorID, ActorName: it.ActorName,
			Action: it.Action, Resource: it.Resource, ResourceID: it.ResourceID, CountyID: it.CountyID,
			RequestID: it.RequestID, IP: it.IP, Detail: detail,
		})
	}
	httptransport.OK(c, gin.H{"items": out, "nextCursor": nextCursor, "hasMore": hasMore})
}

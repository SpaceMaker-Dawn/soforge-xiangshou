package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type Handler struct {
	svc         *caregiverapp.EligibilityService
	profileRepo caregiverapp.SelfProfileRepo
	profileMask caregiverapp.PhoneMasker
}

func NewHandler(svc *caregiverapp.EligibilityService) *Handler { return &Handler{svc: svc} }

// SetSelfProfile wires the /caregiver/me repository + phone masker (bootstrap calls it; kept optional
// so existing NewHandler call sites stay unchanged).
func (h *Handler) SetSelfProfile(repo caregiverapp.SelfProfileRepo, mask caregiverapp.PhoneMasker) {
	h.profileRepo = repo
	h.profileMask = mask
}

func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/caregivers", h.list)
}

// RegisterCaregiverSelf mounts the caregiver's own eligibility read under /api/v1/caregiver.
func (h *Handler) RegisterCaregiverSelf(g *gin.RouterGroup) {
	g.GET("/me", h.myProfile)
	g.GET("/me/eligibility", h.myEligibility)
}

func (h *Handler) myProfile(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.SelfProfile(c.Request.Context(), p, h.profileRepo, h.profileMask)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) myEligibility(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.Me(c.Request.Context(), p)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *Handler) list(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	scope, err := httptransport.ResolveCountyScope(p, c.Query("countyId"))
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	res, err := h.svc.ListFiltered(c.Request.Context(), caregiverapp.CaregiverListFilter{
		CountyID: scope, Status: c.Query("status"), Keyword: c.Query("keyword"), Cursor: c.Query("cursor"), Limit: limit,
	})
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// CredentialHandler mounts the caregiver's own credential surface (GET + POST /caregiver/credentials).
// It is a separate handler from Handler so the eligibility read keeps its own constructor.
type CredentialHandler struct {
	svc *caregiverapp.CredentialService
}

func NewCredentialHandler(svc *caregiverapp.CredentialService) *CredentialHandler {
	return &CredentialHandler{svc: svc}
}

// RegisterCaregiverSelf mounts both routes under the already-authenticated /api/v1/caregiver group.
// Casbin allows the prefix (config/casbin/policy.csv role:caregiver 通配); ownership comes from the
// session's caregiver_id inside the service, never from a query parameter.
func (h *CredentialHandler) RegisterCaregiverSelf(g *gin.RouterGroup) {
	g.GET("/credentials", h.list)
	g.POST("/credentials", h.submit)
}

func (h *CredentialHandler) list(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	res, err := h.svc.List(c.Request.Context(), p)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	// The client model is ApiEnvelope<List<Credential>>; an empty queue must serialize as [].
	if res == nil {
		res = []caregiverapp.CredentialListItem{}
	}
	httptransport.OK(c, res)
}

func (h *CredentialHandler) submit(c *gin.Context) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
		return
	}
	var in caregiverapp.CredentialSubmitInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Submit(c.Request.Context(), p, in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

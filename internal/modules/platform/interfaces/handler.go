package interfaces

import (
	"net/http"

	"github.com/gin-gonic/gin"

	app "guard-care/internal/modules/platform/application"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type FileHandler struct {
	svc *app.FileService
}

func NewFileHandler(svc *app.FileService) *FileHandler { return &FileHandler{svc: svc} }

// RegisterCaregiver mounts the two upload endpoints of the接单端. Casbin already allows
// /api/v1/caregiver/* for role:caregiver (config/casbin/policy.csv); ownership is enforced per row.
func (h *FileHandler) RegisterCaregiver(g *gin.RouterGroup) {
	g.POST("/files/presign", h.presign)
	g.POST("/files/complete", h.complete)
}

func (h *FileHandler) presign(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in app.PresignInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Presign(c.Request.Context(), p, in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

func (h *FileHandler) complete(c *gin.Context) {
	p, ok := principalOrFail(c)
	if !ok {
		return
	}
	var in app.CompleteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httptransport.Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求格式或参数错误", nil)
		return
	}
	res, err := h.svc.Complete(c.Request.Context(), p, in)
	if err != nil {
		httptransport.FailErr(c, err)
		return
	}
	httptransport.OK(c, res)
}

// principalOrFail mirrors the order slice: the Auth middleware already filled the principal, so a
// miss means the route was mounted outside the protected group.
func principalOrFail(c *gin.Context) (httptransport.Principal, bool) {
	p, ok := httptransport.GetPrincipal(c)
	if !ok {
		httptransport.Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
	}
	return p, ok
}

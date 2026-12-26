package interfaces

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type RustFSConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
}

type Handler struct {
	DB     *gorm.DB
	RDB    *redis.Client
	RustFS RustFSConfig
}

func (h *Handler) Register(r *gin.Engine) {
	r.GET("/healthz", h.healthz)
	r.GET("/readyz", h.readyz)
}

func (h *Handler) healthz(c *gin.Context) {
	httptransport.OK(c, gin.H{"status": "ok"})
}

func (h *Handler) readyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	checks := map[string]string{}
	ready := true

	if sqlDB, err := h.DB.DB(); err != nil {
		checks["postgres"] = "down"
		ready = false
	} else if err := sqlDB.PingContext(ctx); err != nil {
		checks["postgres"] = "down"
		ready = false
	} else {
		checks["postgres"] = "ok"
	}

	if h.RDB == nil {
		checks["redis"] = "down"
		ready = false
	} else if err := h.RDB.Ping(ctx).Err(); err != nil {
		checks["redis"] = "down"
		ready = false
	} else {
		checks["redis"] = "ok"
	}

	if h.RustFS.Endpoint == "" {
		checks["rustfs"] = "not_configured"
		ready = false
	} else {
		endpoint := strings.TrimPrefix(strings.TrimPrefix(h.RustFS.Endpoint, "http://"), "https://")
		client, err := minio.New(endpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(h.RustFS.AccessKey, h.RustFS.SecretKey, ""),
			Secure: h.RustFS.UseSSL,
			Region: h.RustFS.Region,
		})
		if err != nil {
			checks["rustfs"] = "down"
			ready = false
		} else if exists, err := client.BucketExists(ctx, h.RustFS.Bucket); err != nil || !exists {
			checks["rustfs"] = "down"
			ready = false
		} else {
			checks["rustfs"] = "ok"
		}
	}

	if !ready {
		httptransport.Fail(c, http.StatusServiceUnavailable, errs.CodeInternal, "service not ready", gin.H{
			"status": "degraded", "checks": checks,
		})
		return
	}
	httptransport.OK(c, gin.H{"status": "ok", "checks": checks})
}

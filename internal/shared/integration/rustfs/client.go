// Package rustfs adapts the private RustFS bucket (S3-compatible) to the platform file slice:
// presigned PUT for client uploads and a HEAD-style stat used to verify what actually landed.
// The bucket stays private: this package never issues public URLs and never returns object bodies,
// so a fileId is only useful together with a server-side verification pass.
//
// Assembly lives in internal/bootstrap/app.go; docs/后端DDD架构.md §"对象存储" owns the upload flow.
package rustfs

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Config mirrors bootstrap.RustFSConfig without importing bootstrap (shared/integration stays a leaf).
type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
}

type Client struct {
	client *minio.Client
	bucket string
}

// New builds the adapter. An empty endpoint is a configuration error rather than a silent no-op:
// the file endpoints must answer 50000 instead of handing out URLs that cannot work.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" {
		return nil, errors.New("rustfs: endpoint is not configured")
	}
	endpoint := strings.TrimPrefix(strings.TrimPrefix(cfg.Endpoint, "http://"), "https://")
	c, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, errors.New("rustfs: bucket is not configured")
	}
	return &Client{client: c, bucket: cfg.Bucket}, nil
}

// PresignPut returns a PUT-only presigned URL valid for ttl. S3 caps V4 presigns at 7 days; the
// caller (platform file service) keeps the deadline in the files row so complete can enforce it.
func (c *Client) PresignPut(ctx context.Context, objectKey string, ttl time.Duration) (string, error) {
	u, err := c.client.PresignedPutObject(ctx, c.bucket, objectKey, ttl)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// StatObject reports the stored object's byte size and content type. exists=false is the honest
// answer for "the client never finished the upload" (404 / NoSuchKey); any other failure is returned
// as an error so the caller can keep the row retryable instead of rejecting a live upload.
func (c *Client) StatObject(ctx context.Context, objectKey string) (sizeBytes int64, contentType string, exists bool, err error) {
	info, err := c.client.StatObject(ctx, c.bucket, objectKey, minio.StatObjectOptions{})
	if err != nil {
		resp := minio.ToErrorResponse(err)
		if resp.StatusCode == http.StatusNotFound || resp.Code == "NoSuchKey" {
			return 0, "", false, nil
		}
		return 0, "", false, err
	}
	return info.Size, info.ContentType, true, nil
}

package bootstrap

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// EnsureRustFSBucket verifies the private bucket exists; in dev it creates the bucket when missing.
// The API stays up even when RustFS is momentarily unavailable (readyz reports it as down).
func EnsureRustFSBucket(cfg *Config) {
	if cfg.RustFS.Endpoint == "" {
		return
	}
	endpoint := strings.TrimPrefix(strings.TrimPrefix(cfg.RustFS.Endpoint, "http://"), "https://")
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.RustFS.AccessKey, cfg.RustFS.SecretKey, ""),
		Secure: cfg.RustFS.UseSSL,
		Region: cfg.RustFS.Region,
	})
	if err != nil {
		log.Printf("[storage] rustfs client init failed: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	exists, err := client.BucketExists(ctx, cfg.RustFS.Bucket)
	if err != nil {
		log.Printf("[storage] rustfs bucket check failed: %v", err)
		return
	}
	if exists {
		return
	}
	if !cfg.IsDev() {
		log.Printf("[storage] rustfs bucket %q does not exist (non-dev: pre-create it in ops)", cfg.RustFS.Bucket)
		return
	}
	if err := client.MakeBucket(ctx, cfg.RustFS.Bucket, minio.MakeBucketOptions{Region: cfg.RustFS.Region}); err != nil {
		log.Printf("[storage] create rustfs bucket failed: %v", err)
		return
	}
	log.Printf("[storage] created dev rustfs bucket %q", cfg.RustFS.Bucket)
}

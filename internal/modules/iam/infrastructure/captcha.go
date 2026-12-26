package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"guard-care/internal/shared/kernel/id"
)

const captchaChars = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

type CaptchaService struct {
	RDB *redis.Client
	Env string
}

func NewCaptchaService(rdb *redis.Client, env string) *CaptchaService {
	return &CaptchaService{RDB: rdb, Env: env}
}

func (s *CaptchaService) key(captchaID string) string {
	return fmt.Sprintf("gc:%s:auth:captcha:%s", s.Env, captchaID)
}

func randomFromCharset(charset string, n int) string {
	var b strings.Builder
	max := big.NewInt(int64(len(charset)))
	for i := 0; i < n; i++ {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			b.WriteByte(charset[0])
			continue
		}
		b.WriteByte(charset[v.Int64()])
	}
	return b.String()
}

func (s *CaptchaService) Issue(ctx context.Context) (string, string, int64, error) {
	code := randomFromCharset(captchaChars, 4)
	captchaID := id.New()
	expiresAt := time.Now().Add(2 * time.Minute).UnixMilli()
	if err := s.RDB.Set(ctx, s.key(captchaID), code, 2*time.Minute).Err(); err != nil {
		return "", "", 0, err
	}
	svg := buildCaptchaSVG(code)
	dataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	return captchaID, dataURL, expiresAt, nil
}

func (s *CaptchaService) VerifyAndConsume(ctx context.Context, captchaID, input string) bool {
	if captchaID == "" || input == "" {
		return false
	}
	stored, err := s.RDB.GetDel(ctx, s.key(captchaID)).Result()
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(stored), strings.TrimSpace(input))
}

func buildCaptchaSVG(code string) string {
	// Simple offline SVG captcha: jittered glyphs plus interference lines. No external assets.
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="132" height="44" viewBox="0 0 132 44">`)
	b.WriteString(`<rect width="132" height="44" rx="8" fill="#F3F6F4"/>`)
	for i := 0; i < 5; i++ {
		x1 := 4 + i*27
		x2 := x1 + 22
		y1 := 8 + (i*7)%28
		y2 := 34 - (i*9)%26
		b.WriteString(fmt.Sprintf(`<path d="M%d %d Q %d %d %d %d" stroke="#B9CCC5" stroke-width="1.2" fill="none"/>`, x1, y1, x1+10, y2, x2, y2))
	}
	for i, ch := range code {
		x := 16 + i*28
		y := 30 + (i%2)*3
		rotate := -14 + (i*11)%28
		b.WriteString(fmt.Sprintf(`<text x="%d" y="%d" transform="rotate(%d %d %d)" font-family="Consolas, monospace" font-size="24" font-weight="700" fill="#0E6B5C">%c</text>`, x, y, rotate, x, y, ch))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

package infrastructure

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"guard-care/internal/shared/kernel/errs"
)

type SMSService struct {
	RDB *redis.Client
	Env string
}

func NewSMSService(rdb *redis.Client, env string) *SMSService {
	return &SMSService{RDB: rdb, Env: env}
}

func (s *SMSService) DevEcho() bool { return strings.EqualFold(s.Env, "dev") }

func (s *SMSService) rateKey(username string) string {
	return fmt.Sprintf("gc:%s:sms:rl:forgot:%s", s.Env, username)
}
func (s *SMSService) codeKey(username string) string {
	return fmt.Sprintf("gc:%s:sms:forgot:%s", s.Env, username)
}
func (s *SMSService) codeFailKey(username string) string {
	return fmt.Sprintf("gc:%s:sms:forgot:fail:%s", s.Env, username)
}

const maxSMSCodeFailures = 5

func sixDigitCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func (s *SMSService) SendForgotCode(ctx context.Context, username, phone string) (string, error) {
	ok, err := s.RDB.SetNX(ctx, s.rateKey(username), "1", 60*time.Second).Result()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errs.TooManyRequests(errs.CodeSMSRateLimited, "验证码发送过于频繁，请 60 秒后再试")
	}
	code := sixDigitCode()
	pipe := s.RDB.TxPipeline()
	pipe.Set(ctx, s.codeKey(username), code, 5*time.Minute)
	pipe.Del(ctx, s.codeFailKey(username))
	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	if s.DevEcho() {
		// Dev-only observability: SMS gateway is not configured in this slice.
		log.Printf("[DEV SMS] forgot-password code for username=%s phone=%s code=%s", username, phone, code)
	}
	return code, nil
}

func (s *SMSService) VerifyForgotCode(ctx context.Context, username, code string) bool {
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	failKey := s.codeFailKey(username)
	if fails, err := s.RDB.Get(ctx, failKey).Int(); err == nil && fails >= maxSMSCodeFailures {
		_ = s.RDB.Del(ctx, s.codeKey(username), failKey).Err()
		return false
	}
	stored, err := s.RDB.Get(ctx, s.codeKey(username)).Result()
	if err != nil {
		return false
	}
	if strings.TrimSpace(stored) != code {
		n, ierr := s.RDB.Incr(ctx, failKey).Result()
		if ierr == nil {
			if n == 1 {
				_ = s.RDB.Expire(ctx, failKey, 5*time.Minute).Err()
			}
			if n >= maxSMSCodeFailures {
				_ = s.RDB.Del(ctx, s.codeKey(username), failKey).Err()
			}
		}
		return false
	}
	_ = s.RDB.Del(ctx, s.codeKey(username), failKey).Err()
	return true
}

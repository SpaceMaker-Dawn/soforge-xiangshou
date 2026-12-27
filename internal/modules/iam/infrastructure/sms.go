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

// maskPhoneForLog keeps at most the first 3 and last 4 digits of a phone number for log lines.
func maskPhoneForLog(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) < 7 {
		return "****"
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

type SMSService struct {
	RDB *redis.Client
	Env string
}

func NewSMSService(rdb *redis.Client, env string) *SMSService {
	return &SMSService{RDB: rdb, Env: env}
}

func (s *SMSService) DevEcho() bool { return strings.EqualFold(s.Env, "dev") }

func (s *SMSService) rateKey(namespace, subject string) string {
	return fmt.Sprintf("gc:%s:sms:rl:%s:%s", s.Env, namespace, subject)
}
func (s *SMSService) codeKey(namespace, subject string) string {
	return fmt.Sprintf("gc:%s:sms:%s:%s", s.Env, namespace, subject)
}
func (s *SMSService) codeFailKey(namespace, subject string) string {
	return fmt.Sprintf("gc:%s:sms:%s:fail:%s", s.Env, namespace, subject)
}

const maxSMSCodeFailures = 5

func sixDigitCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func (s *SMSService) sendCode(ctx context.Context, namespace, subject, phone, logLabel string) (string, error) {
	ok, err := s.RDB.SetNX(ctx, s.rateKey(namespace, subject), "1", 60*time.Second).Result()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errs.TooManyRequests(errs.CodeSMSRateLimited, "验证码发送过于频繁，请 60 秒后再试")
	}
	code := sixDigitCode()
	pipe := s.RDB.TxPipeline()
	pipe.Set(ctx, s.codeKey(namespace, subject), code, 5*time.Minute)
	pipe.Del(ctx, s.codeFailKey(namespace, subject))
	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	if s.DevEcho() {
		// Dev-only observability: SMS gateway is not configured in this slice.
		// The phone number is masked in logs even in dev; only the one-time code is echoed (and only
		// on the dev response path, never in production).
		log.Printf("[DEV SMS] %s code for subject=%s phone=%s code=%s", logLabel, subject, maskPhoneForLog(phone), code)
	}
	return code, nil
}

func (s *SMSService) verifyCode(ctx context.Context, namespace, subject, code string) bool {
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	failKey := s.codeFailKey(namespace, subject)
	if fails, err := s.RDB.Get(ctx, failKey).Int(); err == nil && fails >= maxSMSCodeFailures {
		_ = s.RDB.Del(ctx, s.codeKey(namespace, subject), failKey).Err()
		return false
	}
	stored, err := s.RDB.Get(ctx, s.codeKey(namespace, subject)).Result()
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
				_ = s.RDB.Del(ctx, s.codeKey(namespace, subject), failKey).Err()
			}
		}
		return false
	}
	_ = s.RDB.Del(ctx, s.codeKey(namespace, subject), failKey).Err()
	return true
}

func (s *SMSService) SendForgotCode(ctx context.Context, username, phone string) (string, error) {
	return s.sendCode(ctx, "forgot", username, phone, "forgot-password")
}

func (s *SMSService) VerifyForgotCode(ctx context.Context, username, code string) bool {
	return s.verifyCode(ctx, "forgot", username, code)
}

// SendAppCode sends a CUSTOMER app login/reset verification code keyed by phone hash.
func (s *SMSService) SendAppCode(ctx context.Context, phoneHash, phone string) (string, error) {
	return s.sendCode(ctx, "app", phoneHash, phone, "app")
}

// VerifyAppCode consumes a CUSTOMER app verification code (single use, max 5 failures).
func (s *SMSService) VerifyAppCode(ctx context.Context, phoneHash, code string) bool {
	return s.verifyCode(ctx, "app", phoneHash, code)
}

// SendPatientCode sends a patient-scene SMS code (REVEAL / UPDATE) in its own namespace, isolated
// from login / forgot / app / caregiver codes. 5-minute TTL, 60s rate limit, 5 wrong tries void it.
func (s *SMSService) SendPatientCode(ctx context.Context, phoneHash, phone, scene string) (string, error) {
	scene = strings.ToUpper(strings.TrimSpace(scene))
	return s.sendCode(ctx, "patient:"+scene, phoneHash, phone, "patient-"+strings.ToLower(scene))
}

// VerifyPatientCode consumes a patient-scene code (single use, max 5 failures).
func (s *SMSService) VerifyPatientCode(ctx context.Context, phoneHash, scene, code string) bool {
	scene = strings.ToUpper(strings.TrimSpace(scene))
	return s.verifyCode(ctx, "patient:"+scene, phoneHash, code)
}

// SendCaregiverCode sends a CAREGIVER login verification code keyed by phone hash.
// The namespace is separate from "app", so the same phone number keeps an independent code and
// rate-limit window on the customer and caregiver channels.
func (s *SMSService) SendCaregiverCode(ctx context.Context, phoneHash, phone string) (string, error) {
	return s.sendCode(ctx, "caregiver", phoneHash, phone, "caregiver")
}

// VerifyCaregiverCode consumes a CAREGIVER login code (single use, max 5 failures).
func (s *SMSService) VerifyCaregiverCode(ctx context.Context, phoneHash, code string) bool {
	return s.verifyCode(ctx, "caregiver", phoneHash, code)
}

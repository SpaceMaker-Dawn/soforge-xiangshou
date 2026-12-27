package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// AuthGuardStore implements application.OneTimeAuthStore on Redis.
type AuthGuardStore struct {
	RDB *redis.Client
	Env string
}

func NewAuthGuardStore(rdb *redis.Client, env string) *AuthGuardStore {
	return &AuthGuardStore{RDB: rdb, Env: env}
}

func (s *AuthGuardStore) k(parts string) string {
	return fmt.Sprintf("gc:%s:auth:%s", s.Env, parts)
}

func (s *AuthGuardStore) challengeKey(jti string) string { return s.k("mfa:" + jti) }
func (s *AuthGuardStore) failureKey(jti string) string   { return s.k("mfa:fail:" + jti) }
func (s *AuthGuardStore) resetKey(jti string) string     { return s.k("reset:" + jti) }

func (s *AuthGuardStore) SaveMFAChallenge(ctx context.Context, jti, staffID string, ttl time.Duration) error {
	return s.RDB.Set(ctx, s.challengeKey(jti), staffID, ttl).Err()
}

func (s *AuthGuardStore) GetMFAChallenge(ctx context.Context, jti string) (string, error) {
	val, err := s.RDB.Get(ctx, s.challengeKey(jti)).Result()
	if err == redis.Nil {
		return "", nil
	}
	return val, err
}

func (s *AuthGuardStore) IncrMFAFailure(ctx context.Context, jti string, ttl time.Duration) (int64, error) {
	key := s.failureKey(jti)
	n, err := s.RDB.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 {
		_ = s.RDB.Expire(ctx, key, ttl).Err()
	}
	return n, nil
}

// consumeScript deletes KEYS[1] only when its value equals ARGV[1] (atomic single-use check).
var consumeScript = redis.NewScript(`
local v = redis.call('GET', KEYS[1])
if v == ARGV[1] then
  redis.call('DEL', KEYS[1])
  return 1
end
return 0
`)

func (s *AuthGuardStore) ConsumeMFAChallenge(ctx context.Context, jti, staffID string) (bool, error) {
	n, err := consumeScript.Run(ctx, s.RDB, []string{s.challengeKey(jti)}, staffID).Int()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *AuthGuardStore) ClearMFAChallenge(ctx context.Context, jti string) error {
	return s.RDB.Del(ctx, s.challengeKey(jti), s.failureKey(jti)).Err()
}

func (s *AuthGuardStore) MarkTOTPStep(ctx context.Context, staffID string, step int64, ttl time.Duration) (bool, error) {
	key := s.k(fmt.Sprintf("totp:%s:%d", staffID, step))
	return s.RDB.SetNX(ctx, key, "1", ttl).Result()
}

func (s *AuthGuardStore) SaveResetToken(ctx context.Context, jti, staffID string, ttl time.Duration) error {
	return s.RDB.Set(ctx, s.resetKey(jti), staffID, ttl).Err()
}

func (s *AuthGuardStore) ConsumeResetToken(ctx context.Context, jti, staffID string) (bool, error) {
	n, err := consumeScript.Run(ctx, s.RDB, []string{s.resetKey(jti)}, staffID).Int()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *AuthGuardStore) passwordChangeFailKey(staffID string) string {
	return s.k("pwd-change-fail:" + staffID)
}

func (s *AuthGuardStore) PasswordChangeFailureCount(ctx context.Context, staffID string) (int64, error) {
	n, err := s.RDB.Get(ctx, s.passwordChangeFailKey(staffID)).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	return n, err
}

func (s *AuthGuardStore) IncrPasswordChangeFailure(ctx context.Context, staffID string, ttl time.Duration) (int64, error) {
	key := s.passwordChangeFailKey(staffID)
	pipe := s.RDB.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

func (s *AuthGuardStore) ClearPasswordChangeFailure(ctx context.Context, staffID string) error {
	return s.RDB.Del(ctx, s.passwordChangeFailKey(staffID)).Err()
}

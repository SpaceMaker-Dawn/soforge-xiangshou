package domain

import (
	"context"
)

type StaffRepository interface {
	FindByID(ctx context.Context, id string) (*StaffUser, error)
	FindByUsername(ctx context.Context, username string) (*StaffUser, error)
	FindByEmail(ctx context.Context, email string) (*StaffUser, error)
	FindByPhoneHash(ctx context.Context, phoneHash string) (*StaffUser, error)
	FindBuiltin(ctx context.Context) (*StaffUser, error)
	Create(ctx context.Context, u *StaffUser) error
	Update(ctx context.Context, u *StaffUser) error
	// SetStatus updates only status/updated_at and reports whether a live row matched.
	SetStatus(ctx context.Context, id string, status StaffStatus, nowMs int64) (bool, error)
	// SoftDelete marks a staff account deleted (deleted_at = nowMs) to compensate failed provisioning.
	SoftDelete(ctx context.Context, id string, nowMs int64) error
	// List orders by id DESC (ULID is time-ordered). cursor = last id of previous page.
	List(ctx context.Context, cursor string, limit int) (items []*StaffUser, nextCursor string, hasMore bool, err error)
	Count(ctx context.Context) (total int64, active int64, err error)
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, t *RefreshToken) error
	FindByHash(ctx context.Context, hash string) (*RefreshToken, error)
	Revoke(ctx context.Context, id string, revokedAt int64, replacedByID string) error
	// MarkRotated revokes an active refresh token during rotation; returns false when it was already revoked (concurrent replay).
	MarkRotated(ctx context.Context, id string, rotatedAt int64, replacedByID string) (bool, error)
	RevokeAllForSubject(ctx context.Context, subjectType, subjectID string, nowMs int64) error
}

type LoginLogRepository interface {
	Append(ctx context.Context, l *LoginLog) error
}

type SystemActorRepository interface {
	UpsertIfMissing(ctx context.Context, code, name, description string, nowMs int64) error
	Count(ctx context.Context) (int64, error)
}

package domain

import "context"

type CustomerUserRepository interface {
	FindByEmail(ctx context.Context, email string) (*CustomerUser, error)
	FindByID(ctx context.Context, id string) (*CustomerUser, error)
	Update(ctx context.Context, u *CustomerUser) error
	FindProfile(ctx context.Context, userID string) (*CustomerProfile, error)
}

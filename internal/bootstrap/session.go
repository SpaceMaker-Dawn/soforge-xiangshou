package bootstrap

import (
	"context"

	iamdomain "guard-care/internal/modules/iam/domain"
	iaminfra "guard-care/internal/modules/iam/infrastructure"
	"guard-care/internal/shared/authz"
	"guard-care/internal/shared/kernel/actor"
	httptransport "guard-care/internal/shared/transport/http"
)

// sessionResolver implements httptransport.SessionResolver with live DB + Casbin lookups.
type sessionResolver struct {
	staff *iaminfra.StaffRepo
	roles *authz.CasbinEnforcer
}

func (r *sessionResolver) ResolveSession(ctx context.Context, userID string) (httptransport.Principal, bool, error) {
	u, err := r.staff.FindByID(ctx, userID)
	if err != nil {
		return httptransport.Principal{}, false, err
	}
	if u == nil || u.Status != iamdomain.StaffActive {
		return httptransport.Principal{}, false, nil
	}
	role, err := r.roles.GetRole(u.ID)
	if err != nil {
		return httptransport.Principal{}, false, err
	}
	if role == "" {
		return httptransport.Principal{}, false, nil
	}
	return httptransport.Principal{
		UserID:             u.ID,
		ActorType:          actor.TypeStaff,
		Name:               u.Name,
		RoleCode:           role,
		CountyID:           u.CountyID,
		Channel:            "admin",
		MustChangePassword: u.MustChangePassword,
	}, true, nil
}

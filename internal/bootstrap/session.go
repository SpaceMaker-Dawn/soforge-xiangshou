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
	staff      *iaminfra.StaffRepo
	customers  *iaminfra.CustomerUserRepo
	caregivers *iaminfra.CaregiverAccountRepo
	roles      *authz.CasbinEnforcer
}

func (r *sessionResolver) ResolveSession(ctx context.Context, p httptransport.Principal) (httptransport.Principal, bool, error) {
	if p.Channel == "app" || p.ActorType == actor.TypeCustomer {
		return r.resolveCustomer(ctx, p)
	}
	if p.Channel == "caregiver" || p.ActorType == actor.TypeCaregiver {
		return r.resolveCaregiver(ctx, p)
	}
	u, err := r.staff.FindByID(ctx, p.UserID)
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

func (r *sessionResolver) resolveCustomer(ctx context.Context, p httptransport.Principal) (httptransport.Principal, bool, error) {
	if r.customers == nil {
		return httptransport.Principal{}, false, nil
	}
	u, err := r.customers.FindByID(ctx, p.UserID)
	if err != nil {
		return httptransport.Principal{}, false, err
	}
	if u == nil || u.Status != iamdomain.CustomerActive {
		return httptransport.Principal{}, false, nil
	}
	return httptransport.Principal{
		UserID:    u.ID,
		ActorType: actor.TypeCustomer,
		Name:      p.Name,
		RoleCode:  iamdomain.RoleCustomer,
		Channel:   "app",
		// CountyID carries the bound customers.county_id for CUSTOMER sessions so the shared-order
		// visibility check (订单 county_id = 会话县区) can filter in SQL. Empty until the customer has
		// an archive with a county; visibility code treats empty as "no county filter".
		CountyID: r.customerCounty(ctx, u.ID),
	}, true, nil
}

// customerCounty returns the customer's bound county (customers.county_id) for order visibility.
// Empty when the customer has no archive yet; the visibility rule then applies no county filter.
func (r *sessionResolver) customerCounty(ctx context.Context, userID string) string {
	profile, err := r.customers.FindProfile(ctx, userID)
	if err != nil || profile == nil {
		return ""
	}
	return profile.CountyID
}

// resolveCaregiver reloads the CAREGIVER login account and its linked archive. A session dies when
// the account is not ACTIVE or the caregivers row is gone: p.CaregiverID is the isolation key every
// /api/v1/caregiver read filters on, so it must never come from the token alone.
// caregivers.status (SUSPENDED/BLACKLISTED) is deliberately not a session kill: it blocks accepting
// new offers through the eligibility gate (422 / 43001) while in-progress tasks stay reachable.
func (r *sessionResolver) resolveCaregiver(ctx context.Context, p httptransport.Principal) (httptransport.Principal, bool, error) {
	if r.caregivers == nil {
		return httptransport.Principal{}, false, nil
	}
	a, err := r.caregivers.FindByID(ctx, p.UserID)
	if err != nil {
		return httptransport.Principal{}, false, err
	}
	if !a.IsActive() {
		return httptransport.Principal{}, false, nil
	}
	profile, err := r.caregivers.FindProfile(ctx, a.ID)
	if err != nil {
		return httptransport.Principal{}, false, err
	}
	if profile == nil || profile.CaregiverID == "" || profile.CaregiverDelAt != 0 {
		return httptransport.Principal{}, false, nil
	}
	name := profile.Name
	if name == "" {
		name = p.Name
	}
	countyID := profile.CountyID
	if countyID == "" {
		countyID = p.CountyID
	}
	return httptransport.Principal{
		UserID:      a.ID,
		ActorType:   actor.TypeCaregiver,
		Name:        name,
		RoleCode:    iamdomain.RoleCaregiver,
		CountyID:    countyID,
		Channel:     "caregiver",
		CaregiverID: profile.CaregiverID,
	}, true, nil
}

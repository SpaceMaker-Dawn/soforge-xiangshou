package application

import (
	"context"
	"errors"
	"strings"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
)

type BootstrapOptions struct {
	Username string
	Email    string
	Phone    string
	Password string
	Name     string
	// ResetPolicies (dev/test only): wipe casbin_rule and re-seed from policy.csv before
	// creating the built-in admin, so every test start begins from a deterministic permission
	// state. cmd/bootstrap gates it behind GC_RESET_DEV=1; production never sets it.
	ResetPolicies bool
}

// PolicyResetter is the optional RoleStore capability that wipes casbin_rule and re-seeds the
// default policies (authz.CasbinEnforcer.ResetPolicies).
type PolicyResetter interface {
	ResetPolicies() error
}

type BootstrapResult struct {
	SystemActorsSeeded int
	PoliciesReset      bool
	AdminCreated       bool
	AdminID            string
	AdminUsername      string
	AdminEmail         string
}

type BootstrapService struct {
	staff   domain.StaffRepository
	systems domain.SystemActorRepository
	roles   RoleStore
	hasher  PasswordHasher
	cipher  Cipher
	audit   AuditRecorder
}

func NewBootstrapService(staff domain.StaffRepository, systems domain.SystemActorRepository, roles RoleStore, hasher PasswordHasher, cipher Cipher, audit AuditRecorder) *BootstrapService {
	return &BootstrapService{staff: staff, systems: systems, roles: roles, hasher: hasher, cipher: cipher, audit: audit}
}

func (s *BootstrapService) bootstrapAudit(ctx context.Context, action, resourceID string, detail map[string]any) error {
	if s.audit == nil {
		return nil
	}
	sys := actor.System(actor.SysInit)
	sys.Channel = "bootstrap"
	return s.audit.Record(ctx, AuditEntry{
		Actor: sys, Action: action, Resource: "bootstrap", ResourceID: resourceID, Detail: detail,
	})
}

// Run is idempotent: it seeds all system actors and creates the first built-in super admin only if absent.
// GC_BOOTSTRAP_ADMIN_PASSWORD (and username/phone validation) is only required while no built-in admin exists.
func (s *BootstrapService) Run(ctx context.Context, opts BootstrapOptions) (*BootstrapResult, error) {
	opts.Username = domain.NormalizeUsername(opts.Username)
	if opts.Username == "" {
		opts.Username = "admin"
	}
	if opts.Name == "" {
		opts.Name = "平台超管"
	}
	if strings.TrimSpace(opts.Phone) == "" {
		opts.Phone = "13800000000"
	}

	before, err := s.systems.Count(ctx)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	for _, seed := range actor.SystemActorSeeds {
		if err := s.systems.UpsertIfMissing(ctx, string(seed.Code), seed.Name, seed.Description, now); err != nil {
			return nil, err
		}
	}
	after, err := s.systems.Count(ctx)
	if err != nil {
		return nil, err
	}
	seeded := int(after - before)
	if seeded > 0 {
		if err := s.bootstrapAudit(ctx, "SYSTEM_ACTORS_SEED", string(actor.SysInit), map[string]any{"seeded": seeded}); err != nil {
			return nil, err
		}
	}
	res := &BootstrapResult{SystemActorsSeeded: seeded}

	// Dev/test only: deterministic permission state on every start. After the wipe the built-in
	// admin's role binding must be re-established below (the g rows are gone).
	if opts.ResetPolicies {
		resetter, ok := s.roles.(PolicyResetter)
		if !ok {
			return nil, errors.New("bootstrap: ResetPolicies requested but the role store cannot reset policies")
		}
		if err := resetter.ResetPolicies(); err != nil {
			return nil, err
		}
		res.PoliciesReset = true
	}

	builtin, err := s.staff.FindBuiltin(ctx)
	if err != nil {
		return nil, err
	}
	if builtin != nil {
		res.AdminID = builtin.ID
		res.AdminUsername = builtin.Username
		if res.PoliciesReset {
			// casbin_rule was just wiped: re-bind the built-in super admin so the reset state is usable.
			if err := s.roles.EnsureRole(builtin.ID, domain.RolePlatformAdmin); err != nil {
				return nil, err
			}
		}
		return res, nil
	}

	if !usernameRe.MatchString(opts.Username) {
		return nil, errors.New("bootstrap: invalid GC_BOOTSTRAP_ADMIN_USERNAME (3-32 lowercase letters/digits/._-)")
	}
	if !phoneRe.MatchString(opts.Phone) {
		return nil, errors.New("bootstrap: invalid GC_BOOTSTRAP_ADMIN_PHONE (11 digits)")
	}
	opts.Email = domain.NormalizeEmail(opts.Email)
	if opts.Email != "" && !domain.ValidEmail(opts.Email) {
		return nil, errors.New("bootstrap: invalid GC_BOOTSTRAP_ADMIN_EMAIL")
	}
	if opts.Email != "" {
		if existing, err := s.staff.FindByEmail(ctx, opts.Email); err != nil {
			return nil, err
		} else if existing != nil {
			return nil, errors.New("bootstrap: email already bound to another staff account; choose another GC_BOOTSTRAP_ADMIN_EMAIL")
		}
	}
	if opts.Password == "" {
		return nil, errors.New("bootstrap: GC_BOOTSTRAP_ADMIN_PASSWORD is required on first initialization")
	}
	if msg := domain.PasswordPolicyError(opts.Password); msg != "" {
		return nil, errors.New("bootstrap: GC_BOOTSTRAP_ADMIN_PASSWORD policy violation: " + msg)
	}
	if existing, err := s.staff.FindByUsername(ctx, opts.Username); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errors.New("bootstrap: username already exists but is not a built-in super admin; choose another GC_BOOTSTRAP_ADMIN_USERNAME")
	}
	phoneHash := s.cipher.PhoneHash(opts.Phone)
	if existing, err := s.staff.FindByPhoneHash(ctx, phoneHash); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errors.New("bootstrap: phone already bound to another staff account; choose another GC_BOOTSTRAP_ADMIN_PHONE")
	}
	hash, err := s.hasher.Hash(opts.Password)
	if err != nil {
		return nil, err
	}
	phoneEnc, err := s.cipher.Encrypt(opts.Phone)
	if err != nil {
		return nil, err
	}
	u := &domain.StaffUser{
		Username: opts.Username, Email: opts.Email, PasswordHash: hash, Name: opts.Name, PhoneEnc: phoneEnc, PhoneHash: phoneHash,
		CountyID: "", MFAEnabled: false, IsBuiltin: true, MustChangePassword: true, Status: domain.StaffActive,
	}
	if err := s.staff.Create(ctx, u); err != nil {
		return nil, err
	}
	if err := s.roles.EnsureRole(u.ID, domain.RolePlatformAdmin); err != nil {
		_ = s.staff.SoftDelete(ctx, u.ID, clock.NowMillis())
		return nil, err
	}
	if err := s.bootstrapAudit(ctx, "BOOTSTRAP_ADMIN_CREATE", u.ID, map[string]any{
		"username": u.Username, "roleCode": domain.RolePlatformAdmin,
	}); err != nil {
		return nil, err
	}
	if err := s.bootstrapAudit(ctx, "BOOTSTRAP_ROLE_BIND", u.ID, map[string]any{
		"roleCode": domain.RolePlatformAdmin,
	}); err != nil {
		return nil, err
	}
	res.AdminCreated = true
	res.AdminID = u.ID
	res.AdminUsername = u.Username
	res.AdminEmail = u.Email
	return res, nil
}

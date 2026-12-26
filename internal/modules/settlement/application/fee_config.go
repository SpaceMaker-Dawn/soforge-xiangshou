package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/fee"
	"guard-care/internal/shared/kernel/id"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

// PLATFORM_FEE_UPDATE 已登记在 docs/工程规范与约定.md §7.4（STAFF / platform_fee）；
// 资源是「一次费率调整」这条版本行，因此 resource_id = 新行的 id。
const auditPlatformFeeUpdate = "PLATFORM_FEE_UPDATE"

// ErrFeeRowTaken is what FeeStore.SaveFee returns when uq_platform_fee_active rejects a second live
// row: another admin adjusted the rate first. It stays a sentinel so the application layer never names
// a driver error (same shape as partner ErrHospitalDuplicate).
var ErrFeeRowTaken = errors.New("platform fee live row already replaced")

// feeConfigRoute namespaces idempotency_keys rows for the PUT endpoint (route 列参与唯一键)。
const feeConfigRoute = "PUT /api/v1/admin/settlements/fee-config"

// maxFeeNoteRunes 与 platform_fee_settings.note 的 VARCHAR(255) 同宽（按字计，不越列宽）。
const maxFeeNoteRunes = 255

// FeeConfigSource 告诉前端当前生效值从哪里来：库内活行（DB）还是配置文件缺省（CONFIG）。
// 口径见 docs/API契约与接口清单.md §2.7.5——config.yaml 的 settlement.platformFeeBps 自 2026-12-26
// 起只是「缺省 / cmd/bootstrap 首次 seed」，一旦库里有活行，改 yaml 不再影响已落库值。
const (
	FeeSourceDB     = "DB"
	FeeSourceConfig = "CONFIG"
)

// FeeSetting is one platform_fee_settings row (migrations/000017). Field names map to the snake_case
// columns through GORM's scanner, same as EarningItem.
type FeeSetting struct {
	ID             string
	PlatformFeeBps int
	Note           string
	UpdatedBy      string
	UpdatedByName  string
	CreatedAt      int64
	UpdatedAt      int64
}

// FeeStore is the read/write surface of the single live rate row. The console is the only writer;
// the accrual paths only read it, so 后台计提与接单端试算共用同一行（口径统一由本模块持有）。
type FeeStore interface {
	// CurrentFee returns the live row, or nil when the table has none yet (before the first seed).
	CurrentFee(ctx context.Context) (*FeeSetting, error)
	// SaveFee appends next and soft-deletes prevID in one transaction; the partial unique index
	// uq_platform_fee_active makes a concurrent second writer fail with a unique violation.
	SaveFee(ctx context.Context, next *FeeSetting, prevID string, now int64) error
}

// FeeConfigView is the body of GET/PUT /api/v1/admin/settlements/fee-config.
type FeeConfigView struct {
	PlatformFeeBps int `json:"platformFeeBps"`
	// PlatformFeePercent is the server-rendered label ("20", "12.5") so no client divides by 100 itself.
	PlatformFeePercent string `json:"platformFeePercent"`
	// Source: DB = 库内活行生效, CONFIG = 尚无活行、回落配置文件缺省。
	Source           string `json:"source"`
	Note             string `json:"note,omitempty"`
	UpdatedBy        string `json:"updatedBy,omitempty"`
	UpdatedByName    string `json:"updatedByName,omitempty"`
	UpdatedAt        int64  `json:"updatedAt"`
	ConfigDefaultBps int    `json:"configDefaultBps"`
	MinBps           int    `json:"minBps"`
	MaxBps           int    `json:"maxBps"`
}

// FeeConfigInput is the PUT body. Only the rate and an optional reason are accepted: effective time,
// actor and history are server-owned, so a forged updatedAt/By field simply is not decoded.
type FeeConfigInput struct {
	PlatformFeeBps int    `json:"platformFeeBps"`
	Note           string `json:"note"`
}

// PlatformFeeBps is the single rate read in the process: it resolves the live platform_fee_settings row
// and falls back to the configured default. Since PRE-28 (2026-12-26 裁决) the 接单端收益 view no longer
// calls it — GET /api/v1/caregiver/earnings reports the ledger snapshot — so the accrual below is its
// only caller. Keeping the exported form is deliberate: any future rate surface must go through this
// function rather than read platform_fee_settings or config.yaml again.
func (s *Service) PlatformFeeBps(ctx context.Context) (int, error) { return s.platformFeeBps(ctx) }

// platformFeeBps resolves the rate the accrual must use: the live DB row when there is one, otherwise
// the configured default. 自 PRE-28 起接单端不再读费率（它读账本快照），因此这里只有结算计提一个调用方；
// 同值不再是「两处各算一遍后对齐」，而是「两处读同一行账本」。
func (s *Service) platformFeeBps(ctx context.Context) (int, error) {
	if s.fees == nil {
		return s.defaultFeeBps, nil
	}
	row, err := s.fees.CurrentFee(ctx)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return s.defaultFeeBps, nil
	}
	// 库内值理论上受 chk_platform_fee_bps 约束；脏行（绕过迁移手工写入）必须显式失败，
	// 不能让计提按一个越界费率把钱算反（60000bps 会把陪护员应得扣成负数）。
	if !fee.ValidBps(row.PlatformFeeBps) {
		return 0, errs.Internal("平台抽成费率不合法（库内活行越界）")
	}
	return row.PlatformFeeBps, nil
}

// feeView renders the response shape for a live row (or the config fallback when row is nil).
func (s *Service) feeView(row *FeeSetting) *FeeConfigView {
	if row == nil {
		return &FeeConfigView{
			PlatformFeeBps: s.defaultFeeBps, PlatformFeePercent: fee.PercentLabel(s.defaultFeeBps),
			Source: FeeSourceConfig, UpdatedAt: 0,
			ConfigDefaultBps: s.defaultFeeBps, MinBps: fee.MinBps, MaxBps: fee.MaxBps,
		}
	}
	return &FeeConfigView{
		PlatformFeeBps: row.PlatformFeeBps, PlatformFeePercent: fee.PercentLabel(row.PlatformFeeBps),
		Source: FeeSourceDB, Note: row.Note, UpdatedBy: row.UpdatedBy, UpdatedByName: row.UpdatedByName,
		UpdatedAt: row.UpdatedAt, ConfigDefaultBps: s.defaultFeeBps, MinBps: fee.MinBps, MaxBps: fee.MaxBps,
	}
}

// staffOnly is the in-service half of the permission story: Casbin decides which admin role may read or
// write the rate (config/casbin/policy.csv), and this keeps a CUSTOMER/CAREGIVER token off the platform
// config even if the route is ever mounted on another group. The rate is platform-wide, so no county
// DataScope applies (docs/守伴-项目架构文档.md §8).
func staffOnly(p httptransport.Principal, action string) error {
	if p.ActorType != actor.TypeStaff {
		return errs.Forbidden(errs.CodeForbidden, action+"仅限后台管理身份")
	}
	return nil
}

// GetFeeConfig implements GET /api/v1/admin/settlements/fee-config.
func (s *Service) GetFeeConfig(ctx context.Context, p httptransport.Principal) (*FeeConfigView, error) {
	if err := staffOnly(p, "平台抽成查看"); err != nil {
		return nil, err
	}
	if s.fees == nil {
		return s.feeView(nil), nil
	}
	row, err := s.fees.CurrentFee(ctx)
	if err != nil {
		return nil, err
	}
	return s.feeView(row), nil
}

// UpdateFeeConfig implements PUT /api/v1/admin/settlements/fee-config: Idempotency-Key required,
// one live row replaced per accepted call, PLATFORM_FEE_UPDATE audited.
func (s *Service) UpdateFeeConfig(
	ctx context.Context, p httptransport.Principal, in FeeConfigInput, idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	if err := staffOnly(p, "平台抽成调整"); err != nil {
		return nil, err
	}
	if !fee.ValidBps(in.PlatformFeeBps) {
		return nil, errs.Validation("平台抽成需在 0（含）至 10000（不含）基点之间", map[string]any{
			"fields": []map[string]string{{"field": "platformFeeBps", "reason": "must be within 0..9999 bps"}},
		})
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxFeeNoteRunes {
		return nil, errs.Validation("调整原因过长（最多 255 字）", map[string]any{
			"fields": []map[string]string{{"field": "note", "reason": "too long"}},
		})
	}
	if s.idem == nil {
		return nil, errs.Internal("幂等存储未接入，无法提交调整")
	}
	if strings.TrimSpace(p.UserID) == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "登录状态异常，请重新登录")
	}
	return idem.Run(ctx, s.idem, string(actor.TypeStaff), p.UserID, feeConfigRoute, idemKey, reqHash,
		func() (any, error) { return s.applyFeeBps(ctx, p, in.PlatformFeeBps, note, meta) })
}

// applyFeeBps is the guarded write inside one idempotent run: append the new live row, soft-delete the
// previous one, then audit. An unchanged rate returns the current view without a new version row and
// without an audit entry (no state change, nothing to account for).
func (s *Service) applyFeeBps(
	ctx context.Context, p httptransport.Principal, bps int, note string, meta RequestMeta,
) (*FeeConfigView, error) {
	if s.fees == nil {
		return nil, errs.Internal("平台抽成配置未接入数据库")
	}
	cur, err := s.fees.CurrentFee(ctx)
	if err != nil {
		return nil, err
	}
	if cur != nil && cur.PlatformFeeBps == bps && cur.Note == note {
		return s.feeView(cur), nil
	}
	now := s.now()
	next := &FeeSetting{
		ID: id.New(), PlatformFeeBps: bps, Note: note,
		UpdatedBy: strings.TrimSpace(p.UserID), UpdatedByName: p.Name, CreatedAt: now, UpdatedAt: now,
	}
	prevID := ""
	beforeBps := 0
	sourceBefore := FeeSourceConfig
	if cur != nil {
		prevID, beforeBps, sourceBefore = cur.ID, cur.PlatformFeeBps, FeeSourceDB
	}
	if err := s.fees.SaveFee(ctx, next, prevID, now); err != nil {
		if errors.Is(err, ErrFeeRowTaken) || errs.IsUniqueViolation(err) {
			// uq_platform_fee_active: another admin's adjustment landed first; the console reloads the value.
			return nil, errs.Conflict("平台抽成刚被其他人调整，请刷新后查看当前值")
		}
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: auditPlatformFeeUpdate, Resource: "platform_fee", ResourceID: next.ID,
			RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{
				"beforeBps": beforeBps, "afterBps": bps, "sourceBefore": sourceBefore,
				"beforePercent": fee.PercentLabel(beforeBps), "afterPercent": fee.PercentLabel(bps),
				"note": note,
			},
		})
	}
	// UpdatedByName comes from the session principal rather than a re-read: the row we just wrote is the
	// truth, and re-reading it could already show a newer concurrent adjustment.
	view := s.feeView(next)
	view.UpdatedByName = p.Name
	return view, nil
}

// SeedFeeConfig gives platform_fee_settings its first live row from the configured default. It is the
// only place config.yaml still decides a rate: 幂等且只在表里无活行时写入，重跑 cmd/bootstrap 不会把运营
// 在工作台调过的值冲回缺省（docs/API契约与接口清单.md §2.7.5）。Seeding is not audited: the system
// identity makes no human decision here (docs/工程规范与约定.md §7.2), and the row itself carries
// updated_by = ” as the marker of a config seed rather than an operator edit.
func (s *Service) SeedFeeConfig(ctx context.Context) (bool, error) {
	if s.fees == nil {
		return false, errs.Internal("平台抽成配置未接入数据库")
	}
	cur, err := s.fees.CurrentFee(ctx)
	if err != nil {
		return false, err
	}
	if cur != nil {
		return false, nil
	}
	now := s.now()
	if err := s.fees.SaveFee(ctx, &FeeSetting{
		ID: id.New(), PlatformFeeBps: s.defaultFeeBps,
		Note: "cmd/bootstrap 按配置缺省首次 seed", CreatedAt: now, UpdatedAt: now,
	}, "", now); err != nil {
		if errors.Is(err, ErrFeeRowTaken) || errs.IsUniqueViolation(err) {
			// 两个进程同时首次 seed：先落地的那个生效，本进程不覆盖也不报错。
			return false, nil
		}
		return false, err
	}
	return true, nil
}

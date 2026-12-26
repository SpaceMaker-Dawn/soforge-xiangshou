-- guard-care 000017_platform_fee_config (platform commission rate: single source of truth)
-- Spec: docs/数据库设计.md §3.8.8 and docs/API契约与接口清单.md §2.7.5.
-- 2026-12-26 裁决：平台抽成改为「库内单一真相 + 运营工作台可视化调整」，config.yaml 的
-- settlement.platformFeeBps 降级为「缺省值 / cmd/bootstrap 首次 seed」，不再是运行期权威。
--
-- 形态：追加型版本表 + 单活行。每次调整插入一行并软删上一行（同一事务），因此
--   * 当前费率 = 唯一 deleted_at=0 的行；
--   * 历史调整留在表里，与 operation_logs 的 PLATFORM_FEE_UPDATE 互为佐证；
--   * 已计提的 caregiver_earnings 不回溯（platform_fee_cents 是计提时点快照）。
-- active_key 恒为 1，配合 partial unique index 保证「活行至多一条」由数据库兜底而非应用约定。

CREATE TABLE platform_fee_settings (
    id               CHAR(26)     PRIMARY KEY,
    platform_fee_bps INT          NOT NULL,
    note             VARCHAR(255) NOT NULL DEFAULT '',
    updated_by       CHAR(26)     NOT NULL DEFAULT '',
    active_key       SMALLINT     NOT NULL DEFAULT 1,
    created_at       BIGINT       NOT NULL,
    updated_at       BIGINT       NOT NULL,
    deleted_at       BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_platform_fee_bps CHECK (platform_fee_bps >= 0 AND platform_fee_bps < 10000),
    CONSTRAINT chk_platform_fee_active_key CHECK (active_key = 1)
);
CREATE UNIQUE INDEX uq_platform_fee_active ON platform_fee_settings(active_key) WHERE deleted_at = 0;

COMMENT ON COLUMN platform_fee_settings.platform_fee_bps IS '平台抽成基点（bps），10000=100%，取值 0~9999；计提公式 platform_fee_cents = (gross_cents * bps + 5000) / 10000';
COMMENT ON COLUMN platform_fee_settings.updated_by IS '调整人 staff_users.id；000001 起的首次 seed 由 cmd/bootstrap 写入，留空表示系统初始化';
COMMENT ON COLUMN platform_fee_settings.active_key IS '恒为 1：配合 uq_platform_fee_active 使全表至多一条 deleted_at=0 的活行';

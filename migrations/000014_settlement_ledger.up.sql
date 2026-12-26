-- guard-care 000014_settlement_ledger (ledger accounts/entries, caregiver earnings, settlement batches/items)
-- Spec: docs/数据库设计.md §3.8.5.

CREATE TABLE ledger_accounts (
    id         CHAR(26)    PRIMARY KEY,
    code       VARCHAR(48) NOT NULL,
    name       VARCHAR(64) NOT NULL,
    type       VARCHAR(16) NOT NULL,
    created_at BIGINT      NOT NULL,
    updated_at BIGINT      NOT NULL,
    deleted_at BIGINT      NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_ledger_accounts_code ON ledger_accounts(code) WHERE deleted_at = 0;

CREATE TABLE ledger_entries (
    id           CHAR(26)    PRIMARY KEY,
    order_id     CHAR(26)    NOT NULL DEFAULT '',
    account_code VARCHAR(48) NOT NULL,
    direction    CHAR(1)     NOT NULL,
    amount_cents BIGINT      NOT NULL,
    biz_type     VARCHAR(32) NOT NULL,
    ref_id       CHAR(26)    NOT NULL DEFAULT '',
    created_at   BIGINT      NOT NULL,
    CONSTRAINT chk_ledger_direction CHECK (direction IN ('D','C')),
    CONSTRAINT chk_ledger_amount CHECK (amount_cents > 0)
);
CREATE INDEX idx_ledger_entries_order ON ledger_entries(order_id);
CREATE INDEX idx_ledger_entries_biz ON ledger_entries(biz_type, ref_id);

CREATE TABLE caregiver_earnings (
    id                CHAR(26)    PRIMARY KEY,
    order_id          CHAR(26)    NOT NULL,
    caregiver_id      CHAR(26)    NOT NULL,
    county_id         CHAR(26)    NOT NULL,
    gross_cents       BIGINT      NOT NULL,
    platform_fee_cents BIGINT     NOT NULL,
    net_cents         BIGINT      NOT NULL,
    deducted_cents    BIGINT      NOT NULL DEFAULT 0,
    status            VARCHAR(16) NOT NULL DEFAULT 'ACCRUED',
    available_at      BIGINT      NOT NULL,
    completed_at      BIGINT      NOT NULL,
    settlement_item_id CHAR(26)   NOT NULL DEFAULT '',
    frozen_reason     VARCHAR(64) NOT NULL DEFAULT '',
    created_at        BIGINT      NOT NULL,
    updated_at        BIGINT      NOT NULL,
    deleted_at        BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_earnings_status CHECK (status IN ('ACCRUED','FROZEN','SETTLED'))
);
CREATE UNIQUE INDEX uq_earnings_order ON caregiver_earnings(order_id) WHERE deleted_at = 0;
CREATE INDEX idx_earnings_status_available ON caregiver_earnings(status, available_at) WHERE deleted_at = 0;
CREATE INDEX idx_earnings_caregiver ON caregiver_earnings(caregiver_id, completed_at DESC);

CREATE TABLE settlement_batches (
    id           CHAR(26)    PRIMARY KEY,
    batch_no     VARCHAR(32) NOT NULL,
    county_id    CHAR(26)    NOT NULL,
    period_start BIGINT      NOT NULL,
    period_end   BIGINT      NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'PENDING',
    total_cents  BIGINT      NOT NULL DEFAULT 0,
    item_count   INT         NOT NULL DEFAULT 0,
    created_by   CHAR(26)    NOT NULL DEFAULT '',
    paid_at      BIGINT      NOT NULL DEFAULT 0,
    payout_ref   VARCHAR(64) NOT NULL DEFAULT '',
    created_at   BIGINT      NOT NULL,
    updated_at   BIGINT      NOT NULL,
    deleted_at   BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_settlement_batches_status CHECK (status IN ('PENDING','PAID'))
);
CREATE UNIQUE INDEX uq_settlement_batch_no ON settlement_batches(batch_no) WHERE deleted_at = 0;
CREATE INDEX idx_settlement_batch_county ON settlement_batches(county_id, created_at DESC, id DESC) WHERE deleted_at = 0;

CREATE TABLE settlement_items (
    id           CHAR(26)    PRIMARY KEY,
    batch_id     CHAR(26)    NOT NULL,
    caregiver_id CHAR(26)    NOT NULL,
    amount_cents BIGINT      NOT NULL,
    item_count   INT         NOT NULL DEFAULT 0,
    status       VARCHAR(16) NOT NULL DEFAULT 'PENDING',
    payout_ref   VARCHAR(64) NOT NULL DEFAULT '',
    paid_at      BIGINT      NOT NULL DEFAULT 0,
    created_at   BIGINT      NOT NULL,
    updated_at   BIGINT      NOT NULL,
    deleted_at   BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_settlement_items_status CHECK (status IN ('PENDING','PAID'))
);
CREATE UNIQUE INDEX uq_settlement_item_batch_caregiver ON settlement_items(batch_id, caregiver_id) WHERE deleted_at = 0;

-- Chart of accounts (fixed ids, idempotent).
INSERT INTO ledger_accounts (id, code, name, type, created_at, updated_at, deleted_at) VALUES
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A1', 'PLATFORM_REVENUE', '平台服务收入', 'REVENUE', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A2', 'CAREGIVER_PAYABLE', '陪护员应付款', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A3', 'CUSTOMER_DEPOSIT', '客户预收/在途资金', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A4', 'PASS_THROUGH_PAYABLE', '代收代付款', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A5', 'BANK_SETTLEMENT', '银行结算存款', 'ASSET', 0, 0, 0)
ON CONFLICT (id) DO NOTHING;

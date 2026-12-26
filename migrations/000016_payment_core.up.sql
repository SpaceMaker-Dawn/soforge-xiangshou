-- guard-care 000016_payment_core (payment channel configs, orders, txns, refunds, reconciliation, webhooks)
-- Spec: docs/数据库设计.md §3.8.7 and docs/API契约与接口清单.md §2.7.7.

CREATE TABLE payment_channel_configs (
    id                  CHAR(26)    PRIMARY KEY,
    channel             VARCHAR(16) NOT NULL,
    env                 VARCHAR(16) NOT NULL,
    enabled             BOOLEAN     NOT NULL DEFAULT FALSE,
    merchant_id         VARCHAR(64) NOT NULL DEFAULT '',
    app_id              VARCHAR(64) NOT NULL DEFAULT '',
    trade_types         JSONB       NOT NULL DEFAULT '[]'::jsonb,
    cert_serial_no      VARCHAR(128) NOT NULL DEFAULT '',
    secrets_enc         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    notify_url          VARCHAR(255) NOT NULL DEFAULT '',
    last_validated_at   BIGINT      NOT NULL DEFAULT 0,
    last_validate_ok    BOOLEAN     NOT NULL DEFAULT FALSE,
    sandbox_verified_at BIGINT      NOT NULL DEFAULT 0,
    version             INT         NOT NULL DEFAULT 0,
    updated_by          CHAR(26)    NOT NULL DEFAULT '',
    created_at          BIGINT      NOT NULL,
    updated_at          BIGINT      NOT NULL,
    deleted_at          BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_payment_channel CHECK (channel IN ('WECHAT','ALIPAY')),
    CONSTRAINT chk_payment_env CHECK (env IN ('SANDBOX','PRODUCTION'))
);
CREATE UNIQUE INDEX uq_payment_channel_env ON payment_channel_configs(channel, env) WHERE deleted_at = 0;

CREATE TABLE payment_orders (
    id             CHAR(26)     PRIMARY KEY,
    order_id       CHAR(26)     NOT NULL,
    out_trade_no   VARCHAR(64)  NOT NULL,
    channel        VARCHAR(16)  NOT NULL,
    trade_type     VARCHAR(16)  NOT NULL DEFAULT 'APP',
    env            VARCHAR(16)  NOT NULL DEFAULT 'PRODUCTION',
    amount_cents   BIGINT       NOT NULL,
    status         VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
    prepay_id      VARCHAR(128) NOT NULL DEFAULT '',
    pay_params     JSONB        NOT NULL DEFAULT '{}'::jsonb,
    transaction_id VARCHAR(128) NOT NULL DEFAULT '',
    paid_at        BIGINT       NOT NULL DEFAULT 0,
    created_at     BIGINT       NOT NULL,
    updated_at     BIGINT       NOT NULL,
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_payment_orders_status CHECK (status IN ('PENDING','SUCCESS','CLOSED','REFUNDING','REFUNDED'))
);
CREATE UNIQUE INDEX uq_payment_orders_out_trade_no ON payment_orders(out_trade_no);
CREATE INDEX idx_payment_orders_order ON payment_orders(order_id, status) WHERE deleted_at = 0;

CREATE TABLE payment_txns (
    id               CHAR(26)     PRIMARY KEY,
    payment_order_id CHAR(26)     NOT NULL,
    out_trade_no     VARCHAR(64)  NOT NULL,
    transaction_id   VARCHAR(128) NOT NULL,
    channel          VARCHAR(16)  NOT NULL,
    amount_cents     BIGINT       NOT NULL,
    raw              JSONB        NOT NULL DEFAULT '{}'::jsonb,
    verified         BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at       BIGINT       NOT NULL
);
CREATE UNIQUE INDEX uq_payment_txns_transaction ON payment_txns(transaction_id);
CREATE INDEX idx_payment_txns_payment_order ON payment_txns(payment_order_id);

CREATE TABLE refund_orders (
    id               CHAR(26)     PRIMARY KEY,
    order_id         CHAR(26)     NOT NULL,
    payment_order_id CHAR(26)     NOT NULL,
    refund_no        VARCHAR(64)  NOT NULL,
    channel          VARCHAR(16)  NOT NULL,
    amount_cents     BIGINT       NOT NULL,
    reason           VARCHAR(255) NOT NULL DEFAULT '',
    status           VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
    refund_id        VARCHAR(128) NOT NULL DEFAULT '',
    refunded_at      BIGINT       NOT NULL DEFAULT 0,
    created_at       BIGINT       NOT NULL,
    updated_at       BIGINT       NOT NULL,
    deleted_at       BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_refund_orders_status CHECK (status IN ('PENDING','SUCCESS','FAILED'))
);
CREATE UNIQUE INDEX uq_refund_orders_refund_no ON refund_orders(refund_no);
CREATE INDEX idx_refund_orders_order ON refund_orders(order_id, status) WHERE deleted_at = 0;

CREATE TABLE payment_reconciliation (
    id         CHAR(26)     PRIMARY KEY,
    channel    VARCHAR(16)  NOT NULL,
    env        VARCHAR(16)  NOT NULL,
    bill_date  VARCHAR(10)  NOT NULL,
    status     VARCHAR(24)  NOT NULL DEFAULT 'BALANCED',
    diff_count INT          NOT NULL DEFAULT 0,
    summary    JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at BIGINT       NOT NULL
);
CREATE UNIQUE INDEX uq_payment_reconciliation_day ON payment_reconciliation(channel, env, bill_date);

CREATE TABLE webhook_events (
    id           CHAR(26)     PRIMARY KEY,
    channel      VARCHAR(16)  NOT NULL,
    event_type   VARCHAR(64)  NOT NULL DEFAULT '',
    event_key    VARCHAR(128) NOT NULL,
    payload      JSONB        NOT NULL DEFAULT '{}'::jsonb,
    status       VARCHAR(16)  NOT NULL DEFAULT 'RECEIVED',
    processed_at BIGINT       NOT NULL DEFAULT 0,
    created_at   BIGINT       NOT NULL
);
CREATE UNIQUE INDEX uq_webhook_events_key ON webhook_events(event_key);

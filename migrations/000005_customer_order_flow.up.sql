-- guard-care 000005_customer_order_flow (customer app auth/quote/order slice)
-- Adds customer order display/snapshot fields and a DB-backed Idempotency-Key ledger.

ALTER TABLE orders
    ADD COLUMN patient_id        CHAR(26)     NOT NULL DEFAULT '',
    ADD COLUMN hospital_name     VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN campus            VARCHAR(64)  NOT NULL DEFAULT '门诊楼',
    ADD COLUMN remark            VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN consent_version   VARCHAR(32)  NOT NULL DEFAULT '',
    ADD COLUMN contract_version  VARCHAR(32)  NOT NULL DEFAULT '',
    ADD COLUMN review_stars      INT          NOT NULL DEFAULT 0,
    ADD COLUMN review_text       VARCHAR(1000) NOT NULL DEFAULT '',
    ADD COLUMN review_tags       JSONB        NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN checkin_distance_m INT         NOT NULL DEFAULT 0;

CREATE INDEX idx_orders_customer_status_created ON orders(customer_id, status, created_at DESC, id DESC) WHERE deleted_at = 0;

CREATE TABLE idempotency_keys (
    id              CHAR(26)     PRIMARY KEY,
    actor_type      VARCHAR(16)  NOT NULL CHECK (actor_type IN ('STAFF','CUSTOMER','CAREGIVER','SYSTEM')),
    actor_id        CHAR(26)     NOT NULL,
    route           VARCHAR(128) NOT NULL,
    idem_key        VARCHAR(128) NOT NULL,
    request_hash    CHAR(64)     NOT NULL,
    response_status INT          NOT NULL DEFAULT 0,
    response_body   JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at      BIGINT       NOT NULL,
    expires_at      BIGINT       NOT NULL
);
CREATE UNIQUE INDEX uq_idempotency_actor_route_key ON idempotency_keys(actor_type, actor_id, route, idem_key);
CREATE INDEX idx_idempotency_expires ON idempotency_keys(expires_at);

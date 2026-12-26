-- guard-care 000001_init (auth slice)
-- ULID char(26) primary keys; Unix millisecond bigint timestamps; soft delete via deleted_at = 0.
-- casbin_rule is created and maintained by gorm-adapter, not in this migration.

CREATE TABLE staff_users (
    id                   CHAR(26)     PRIMARY KEY,
    username             VARCHAR(64)  NOT NULL,
    password_hash        VARCHAR(255) NOT NULL,
    name                 VARCHAR(64)  NOT NULL,
    phone_enc            TEXT         NOT NULL DEFAULT '',
    phone_hash           CHAR(64)     NOT NULL DEFAULT '',
    county_id            CHAR(26),
    mfa_enabled          BOOLEAN      NOT NULL DEFAULT FALSE,
    mfa_secret_enc       TEXT         NOT NULL DEFAULT '',
    mfa_bound_at         BIGINT       NOT NULL DEFAULT 0,
    is_builtin           BOOLEAN      NOT NULL DEFAULT FALSE,
    must_change_password BOOLEAN      NOT NULL DEFAULT FALSE,
    failed_attempts      INT          NOT NULL DEFAULT 0,
    locked_until         BIGINT       NOT NULL DEFAULT 0,
    password_changed_at  BIGINT       NOT NULL DEFAULT 0,
    last_login_at        BIGINT       NOT NULL DEFAULT 0,
    status               VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at           BIGINT       NOT NULL,
    updated_at           BIGINT       NOT NULL,
    deleted_at           BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_staff_users_status CHECK (status IN ('ACTIVE','SUSPENDED','DISABLED'))
);
CREATE UNIQUE INDEX uq_staff_users_username ON staff_users(username) WHERE deleted_at = 0;
CREATE UNIQUE INDEX uq_staff_users_phone ON staff_users(phone_hash) WHERE deleted_at = 0;
CREATE INDEX idx_staff_users_created ON staff_users(created_at DESC, id DESC) WHERE deleted_at = 0;

CREATE TABLE users (
    id             CHAR(26)     PRIMARY KEY,
    phone_hash     CHAR(64)     NOT NULL DEFAULT '',
    phone_enc      TEXT         NOT NULL DEFAULT '',
    wechat_openid  VARCHAR(128) NOT NULL DEFAULT '',
    wechat_unionid VARCHAR(128) NOT NULL DEFAULT '',
    status         VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at     BIGINT       NOT NULL,
    updated_at     BIGINT       NOT NULL,
    deleted_at     BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_users_phone ON users(phone_hash) WHERE deleted_at = 0 AND phone_hash <> '';

CREATE TABLE caregiver_accounts (
    id            CHAR(26)     PRIMARY KEY,
    caregiver_id  CHAR(26)     NOT NULL,
    phone_hash    CHAR(64)     NOT NULL,
    phone_enc     TEXT         NOT NULL,
    password_hash VARCHAR(255) NOT NULL DEFAULT '',
    status        VARCHAR(24)  NOT NULL DEFAULT 'PENDING_ACTIVATION',
    activated_at  BIGINT       NOT NULL DEFAULT 0,
    last_login_at BIGINT       NOT NULL DEFAULT 0,
    created_at    BIGINT       NOT NULL,
    updated_at    BIGINT       NOT NULL,
    deleted_at    BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_caregiver_accounts_status CHECK (status IN ('PENDING_ACTIVATION','ACTIVE','SUSPENDED','DISABLED'))
);
CREATE UNIQUE INDEX uq_caregiver_accounts_caregiver ON caregiver_accounts(caregiver_id) WHERE deleted_at = 0;
CREATE UNIQUE INDEX uq_caregiver_accounts_phone ON caregiver_accounts(phone_hash) WHERE deleted_at = 0;

CREATE TABLE system_actors (
    code        VARCHAR(32)  PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    status      VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at  BIGINT       NOT NULL,
    updated_at  BIGINT       NOT NULL,
    CONSTRAINT chk_system_actors_status CHECK (status IN ('ACTIVE','DISABLED'))
);

CREATE TABLE refresh_tokens (
    id             CHAR(26)    PRIMARY KEY,
    subject_type   VARCHAR(16) NOT NULL CHECK (subject_type IN ('STAFF','CUSTOMER','CAREGIVER')),
    subject_id     CHAR(26)    NOT NULL,
    token_hash     CHAR(64)    NOT NULL UNIQUE,
    expires_at     BIGINT      NOT NULL,
    revoked_at     BIGINT      NOT NULL DEFAULT 0,
    replaced_by_id CHAR(26)    NOT NULL DEFAULT '',
    ip             VARCHAR(64) NOT NULL DEFAULT '',
    user_agent     VARCHAR(255) NOT NULL DEFAULT '',
    created_at     BIGINT      NOT NULL
);
CREATE INDEX idx_refresh_tokens_subject ON refresh_tokens(subject_type, subject_id);
CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens(expires_at);

CREATE TABLE login_logs (
    id           CHAR(26)     PRIMARY KEY,
    subject_type VARCHAR(16)  NOT NULL CHECK (subject_type IN ('STAFF','CUSTOMER','CAREGIVER')),
    subject_id   CHAR(26)     NOT NULL DEFAULT '',
    channel      VARCHAR(16)  NOT NULL,
    ip           VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent   VARCHAR(255) NOT NULL DEFAULT '',
    success      BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at   BIGINT       NOT NULL
);
CREATE INDEX idx_login_logs_subject_created ON login_logs(subject_type, subject_id, created_at DESC);

CREATE TABLE audit_logs (
    id          CHAR(26)     PRIMARY KEY,
    actor_type  VARCHAR(16)  NOT NULL CHECK (actor_type IN ('STAFF','CUSTOMER','CAREGIVER','SYSTEM')),
    actor_id    VARCHAR(32)  NOT NULL,
    actor_name  VARCHAR(64)  NOT NULL DEFAULT '',
    action      VARCHAR(64)  NOT NULL,
    resource    VARCHAR(48)  NOT NULL,
    resource_id VARCHAR(64)  NOT NULL DEFAULT '',
    county_id   CHAR(26)     NOT NULL DEFAULT '',
    request_id  VARCHAR(64)  NOT NULL DEFAULT '',
    ip          VARCHAR(64)  NOT NULL DEFAULT '',
    detail      JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at  BIGINT       NOT NULL
);
CREATE INDEX idx_audit_created ON audit_logs(created_at DESC, id DESC);
CREATE INDEX idx_audit_actor_created ON audit_logs(actor_type, actor_id, created_at DESC);
CREATE INDEX idx_audit_action_created ON audit_logs(action, created_at DESC);
CREATE INDEX idx_audit_county_created ON audit_logs(county_id, created_at DESC);

CREATE TABLE data_access_logs (
    id          CHAR(26)     PRIMARY KEY,
    actor_type  VARCHAR(16)  NOT NULL CHECK (actor_type IN ('STAFF','CUSTOMER','CAREGIVER','SYSTEM')),
    actor_id    VARCHAR(32)  NOT NULL,
    actor_name  VARCHAR(64)  NOT NULL DEFAULT '',
    resource    VARCHAR(48)  NOT NULL,
    resource_id VARCHAR(64)  NOT NULL DEFAULT '',
    purpose     VARCHAR(128) NOT NULL DEFAULT '',
    fields      JSONB        NOT NULL DEFAULT '[]'::jsonb,
    created_at  BIGINT       NOT NULL
);
CREATE INDEX idx_data_access_actor_created ON data_access_logs(actor_type, actor_id, created_at DESC);

CREATE TABLE caregivers (
    id               CHAR(26)     PRIMARY KEY,
    name             VARCHAR(64)  NOT NULL,
    phone_enc        TEXT         NOT NULL DEFAULT '',
    phone_hash       CHAR(64)     NOT NULL DEFAULT '',
    county_id        CHAR(26)     NOT NULL,
    status           VARCHAR(24)  NOT NULL DEFAULT 'ONBOARDING',
    rating           INT          NOT NULL DEFAULT 0,
    completed_orders INT          NOT NULL DEFAULT 0,
    created_at       BIGINT       NOT NULL,
    updated_at       BIGINT       NOT NULL,
    deleted_at       BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_caregivers_county_status ON caregivers(county_id, status) WHERE deleted_at = 0;

CREATE TABLE orders (
    id                  CHAR(26)     PRIMARY KEY,
    order_no            VARCHAR(32)  NOT NULL,
    customer_id         CHAR(26)     NOT NULL,
    county_id           CHAR(26)     NOT NULL,
    sku_code            VARCHAR(32)  NOT NULL,
    category            VARCHAR(24)  NOT NULL,
    status              VARCHAR(24)  NOT NULL,
    payment_status      VARCHAR(24)  NOT NULL,
    total_cents         BIGINT       NOT NULL DEFAULT 0,
    paid_cents          BIGINT       NOT NULL DEFAULT 0,
    refunded_cents      BIGINT       NOT NULL DEFAULT 0,
    scheduled_start_at  BIGINT       NOT NULL,
    scheduled_end_at    BIGINT       NOT NULL,
    actual_checkin_at   BIGINT       NOT NULL DEFAULT 0,
    actual_checkout_at  BIGINT       NOT NULL DEFAULT 0,
    version             INT          NOT NULL DEFAULT 0,
    created_at          BIGINT       NOT NULL,
    updated_at          BIGINT       NOT NULL,
    deleted_at          BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_orders_status CHECK (status IN (
        'DRAFT','PENDING_PAY','PAID','DISPATCHING','ASSIGNED','ACCEPTED','EN_ROUTE',
        'IN_SERVICE','PENDING_CONFIRM','COMPLETED','CANCELLED','REFUNDING','REFUNDED','AFTER_SALES'
    ))
);
CREATE UNIQUE INDEX uq_orders_order_no_active ON orders(order_no) WHERE deleted_at = 0;
CREATE INDEX idx_orders_customer_created ON orders(customer_id, created_at DESC, id DESC) WHERE deleted_at = 0;
CREATE INDEX idx_orders_county_status_created ON orders(county_id, status, created_at DESC) WHERE deleted_at = 0;
CREATE INDEX idx_orders_status_created ON orders(status, created_at DESC) WHERE deleted_at = 0;

CREATE TABLE incidents (
    id          CHAR(26)     PRIMARY KEY,
    order_id    CHAR(26)     NOT NULL,
    reporter_id CHAR(26)     NOT NULL,
    type        VARCHAR(32)  NOT NULL,
    severity    VARCHAR(16)  NOT NULL,
    description TEXT         NOT NULL DEFAULT '',
    status      VARCHAR(24)  NOT NULL DEFAULT 'OPEN',
    resolution  TEXT         NOT NULL DEFAULT '',
    closed_at   BIGINT       NOT NULL DEFAULT 0,
    created_at  BIGINT       NOT NULL,
    updated_at  BIGINT       NOT NULL,
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_incidents_status ON incidents(status, created_at DESC) WHERE deleted_at = 0;

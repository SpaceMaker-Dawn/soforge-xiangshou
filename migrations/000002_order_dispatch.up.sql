-- guard-care 000002_order_dispatch (order workbench + manual dispatch slice)
-- ULID char(26) primary keys; Unix millisecond bigint timestamps; soft delete via deleted_at = 0.

CREATE TABLE counties (
    id         CHAR(26)     PRIMARY KEY,
    code       VARCHAR(32)  NOT NULL,
    name       VARCHAR(64)  NOT NULL,
    province   VARCHAR(32)  NOT NULL DEFAULT '',
    city       VARCHAR(32)  NOT NULL DEFAULT '',
    status     VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at BIGINT       NOT NULL,
    updated_at BIGINT       NOT NULL,
    deleted_at BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_counties_code ON counties(code) WHERE deleted_at = 0;

CREATE TABLE service_skus (
    id                 CHAR(26)     PRIMARY KEY,
    code               VARCHAR(32)  NOT NULL,
    category           VARCHAR(24)  NOT NULL,
    name               VARCHAR(64)  NOT NULL,
    description        VARCHAR(255) NOT NULL DEFAULT '',
    unit               VARCHAR(16)  NOT NULL DEFAULT '次',
    task_template      JSONB        NOT NULL DEFAULT '[]'::jsonb,
    requires_care_aide BOOLEAN      NOT NULL DEFAULT FALSE,
    status             VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at         BIGINT       NOT NULL,
    updated_at         BIGINT       NOT NULL,
    deleted_at         BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_service_skus_code ON service_skus(code) WHERE deleted_at = 0;

CREATE TABLE price_books (
    id             CHAR(26)    PRIMARY KEY,
    county_id      CHAR(26)    NOT NULL,
    version        VARCHAR(24) NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'DRAFT',
    effective_from BIGINT      NOT NULL DEFAULT 0,
    published_at   BIGINT      NOT NULL DEFAULT 0,
    created_at     BIGINT      NOT NULL,
    updated_at     BIGINT      NOT NULL,
    deleted_at     BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_price_books_status CHECK (status IN ('DRAFT','PUBLISHED','ARCHIVED'))
);
CREATE UNIQUE INDEX uq_price_books_county_version ON price_books(county_id, version) WHERE deleted_at = 0;
CREATE INDEX idx_price_books_county_status ON price_books(county_id, status) WHERE deleted_at = 0;

CREATE TABLE price_book_items (
    id            CHAR(26)    PRIMARY KEY,
    price_book_id CHAR(26)    NOT NULL,
    sku_code      VARCHAR(32) NOT NULL,
    price_cents   BIGINT      NOT NULL CHECK (price_cents >= 0),
    included      JSONB       NOT NULL DEFAULT '[]'::jsonb,
    excluded      JSONB       NOT NULL DEFAULT '[]'::jsonb,
    created_at    BIGINT      NOT NULL,
    updated_at    BIGINT      NOT NULL,
    deleted_at    BIGINT      NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_price_book_items_book_sku ON price_book_items(price_book_id, sku_code) WHERE deleted_at = 0;

CREATE TABLE customers (
    id         CHAR(26)    PRIMARY KEY,
    user_id    CHAR(26)    NOT NULL DEFAULT '',
    name       VARCHAR(64) NOT NULL,
    phone_enc  TEXT        NOT NULL DEFAULT '',
    phone_hash CHAR(64)    NOT NULL DEFAULT '',
    county_id  CHAR(26)    NOT NULL,
    created_at BIGINT      NOT NULL,
    updated_at BIGINT      NOT NULL,
    deleted_at BIGINT      NOT NULL DEFAULT 0
);
CREATE INDEX idx_customers_county ON customers(county_id) WHERE deleted_at = 0;

CREATE TABLE patients (
    id                  CHAR(26)    PRIMARY KEY,
    customer_id         CHAR(26)    NOT NULL,
    name                VARCHAR(64) NOT NULL,
    gender              VARCHAR(8)  NOT NULL DEFAULT '',
    birth_year          INT         NOT NULL DEFAULT 0,
    county_id           CHAR(26)    NOT NULL,
    default_hospital_id CHAR(26)    NOT NULL DEFAULT '',
    risk_level          VARCHAR(16) NOT NULL DEFAULT 'NORMAL',
    created_at          BIGINT      NOT NULL,
    updated_at          BIGINT      NOT NULL,
    deleted_at          BIGINT      NOT NULL DEFAULT 0
);
CREATE INDEX idx_patients_customer ON patients(customer_id) WHERE deleted_at = 0;

CREATE TABLE caregiver_credentials (
    id           CHAR(26)     PRIMARY KEY,
    caregiver_id CHAR(26)     NOT NULL,
    type         VARCHAR(32)  NOT NULL,
    number_enc   TEXT         NOT NULL DEFAULT '',
    issuer       VARCHAR(128) NOT NULL DEFAULT '',
    level        VARCHAR(32)  NOT NULL DEFAULT '',
    file_id      CHAR(26),
    verified     BOOLEAN      NOT NULL DEFAULT FALSE,
    verified_at  BIGINT       NOT NULL DEFAULT 0,
    verified_by  CHAR(26),
    expires_at   BIGINT       NOT NULL,
    created_at   BIGINT       NOT NULL,
    updated_at   BIGINT       NOT NULL,
    deleted_at   BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_credentials_caregiver ON caregiver_credentials(caregiver_id) WHERE deleted_at = 0;
CREATE INDEX idx_credentials_expiring ON caregiver_credentials(expires_at) WHERE deleted_at = 0;

CREATE TABLE order_items (
    id               CHAR(26)     PRIMARY KEY,
    order_id         CHAR(26)     NOT NULL,
    sku_code         VARCHAR(32)  NOT NULL,
    name             VARCHAR(64)  NOT NULL,
    quantity         INT          NOT NULL DEFAULT 1,
    unit_price_cents BIGINT       NOT NULL DEFAULT 0,
    amount_cents     BIGINT       NOT NULL DEFAULT 0,
    created_at       BIGINT       NOT NULL,
    updated_at       BIGINT       NOT NULL,
    deleted_at       BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_order_items_order ON order_items(order_id) WHERE deleted_at = 0;

CREATE TABLE order_patient_snapshots (
    order_id   CHAR(26) PRIMARY KEY,
    patient_id CHAR(26) NOT NULL DEFAULT '',
    snapshot   JSONB    NOT NULL DEFAULT '{}'::jsonb,
    created_at BIGINT   NOT NULL
);

CREATE TABLE order_price_snapshots (
    order_id            CHAR(26)    PRIMARY KEY,
    price_book_id       CHAR(26)    NOT NULL,
    price_book_version  VARCHAR(24) NOT NULL,
    snapshot            JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at          BIGINT      NOT NULL
);

CREATE TABLE order_status_logs (
    id            CHAR(26)    PRIMARY KEY,
    order_id      CHAR(26)    NOT NULL,
    from_status   VARCHAR(24) NOT NULL DEFAULT '',
    to_status     VARCHAR(24) NOT NULL,
    operator_type VARCHAR(16) NOT NULL CHECK (operator_type IN ('STAFF','CUSTOMER','CAREGIVER','SYSTEM')),
    operator_id   VARCHAR(32) NOT NULL DEFAULT '',
    operator_name VARCHAR(64) NOT NULL DEFAULT '',
    channel       VARCHAR(16) NOT NULL DEFAULT '',
    reason        VARCHAR(255) NOT NULL DEFAULT '',
    request_id    VARCHAR(64) NOT NULL DEFAULT '',
    created_at    BIGINT      NOT NULL
);
CREATE INDEX idx_order_status_logs_order ON order_status_logs(order_id, created_at, id);

CREATE TABLE order_assignments (
    id           CHAR(26)    PRIMARY KEY,
    order_id     CHAR(26)    NOT NULL,
    caregiver_id CHAR(26)    NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'OFFERED',
    offered_at   BIGINT      NOT NULL,
    expires_at   BIGINT      NOT NULL,
    accepted_at  BIGINT      NOT NULL DEFAULT 0,
    created_at   BIGINT      NOT NULL,
    updated_at   BIGINT      NOT NULL,
    CONSTRAINT chk_order_assignments_status CHECK (status IN ('OFFERED','ACCEPTED','REJECTED','EXPIRED','CANCELLED'))
);
CREATE INDEX idx_order_assignments_order ON order_assignments(order_id, created_at DESC);
CREATE UNIQUE INDEX uq_order_assignments_active ON order_assignments(order_id, caregiver_id) WHERE status IN ('OFFERED','ACCEPTED');

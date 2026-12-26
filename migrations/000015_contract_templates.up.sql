-- guard-care 000015_contract_templates (contract templates / instances / consent records)
-- Spec: docs/数据库设计.md §3.8.6.

CREATE TABLE contract_templates (
    id             CHAR(26)     PRIMARY KEY,
    code           VARCHAR(48)  NOT NULL,
    name           VARCHAR(128) NOT NULL,
    version        VARCHAR(24)  NOT NULL,
    scene          VARCHAR(128) NOT NULL DEFAULT '',
    content        TEXT         NOT NULL DEFAULT '',
    file_id        CHAR(26),
    status         VARCHAR(16)  NOT NULL DEFAULT 'DRAFT',
    effective_from BIGINT       NOT NULL DEFAULT 0,
    published_at   BIGINT       NOT NULL DEFAULT 0,
    published_by   CHAR(26)     NOT NULL DEFAULT '',
    created_at     BIGINT       NOT NULL,
    updated_at     BIGINT       NOT NULL,
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_contract_templates_status CHECK (status IN ('DRAFT','PUBLISHED','ARCHIVED'))
);
CREATE UNIQUE INDEX uq_contract_templates_code_version ON contract_templates(code, version) WHERE deleted_at = 0;
CREATE INDEX idx_contract_templates_code_status ON contract_templates(code, status) WHERE deleted_at = 0;

CREATE TABLE contract_instances (
    id               CHAR(26)    PRIMARY KEY,
    order_id         CHAR(26)    NOT NULL,
    template_code    VARCHAR(48) NOT NULL,
    template_version VARCHAR(24) NOT NULL,
    customer_id      CHAR(26)    NOT NULL DEFAULT '',
    status           VARCHAR(16) NOT NULL DEFAULT 'PENDING',
    signed_at        BIGINT      NOT NULL DEFAULT 0,
    sign_channel     VARCHAR(16) NOT NULL DEFAULT '',
    evidence         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at       BIGINT      NOT NULL,
    updated_at       BIGINT      NOT NULL,
    deleted_at       BIGINT      NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_contract_instances_order_template ON contract_instances(order_id, template_code, template_version) WHERE deleted_at = 0;
CREATE INDEX idx_contract_instances_order ON contract_instances(order_id) WHERE deleted_at = 0;

CREATE TABLE consent_records (
    id               CHAR(26)    PRIMARY KEY,
    subject_id       CHAR(26)    NOT NULL,
    subject_type     VARCHAR(16) NOT NULL DEFAULT 'CUSTOMER',
    template_code    VARCHAR(48) NOT NULL,
    template_version VARCHAR(24) NOT NULL,
    channel          VARCHAR(16) NOT NULL DEFAULT '',
    ip               VARCHAR(64) NOT NULL DEFAULT '',
    device           VARCHAR(128) NOT NULL DEFAULT '',
    evidence         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    signed_at        BIGINT      NOT NULL,
    created_at       BIGINT      NOT NULL
);
CREATE INDEX idx_consent_records_subject ON consent_records(subject_id, signed_at DESC);

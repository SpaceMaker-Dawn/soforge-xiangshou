-- guard-care 000013_partner_access (partner orgs, licenses, vehicles, drivers, hospital access agreements)
-- Spec: docs/数据库设计.md §3.8.4.

CREATE TABLE partner_orgs (
    id          CHAR(26)     PRIMARY KEY,
    county_id   CHAR(26)     NOT NULL,
    type        VARCHAR(16)  NOT NULL,
    name        VARCHAR(128) NOT NULL,
    contact_enc TEXT         NOT NULL DEFAULT '',
    status      VARCHAR(16)  NOT NULL DEFAULT 'ONBOARDING',
    created_at  BIGINT       NOT NULL,
    updated_at  BIGINT       NOT NULL,
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    CONSTRAINT chk_partner_orgs_type CHECK (type IN ('HOSPITAL','TRANSPORT','FOOD','CARE_COMPANY')),
    CONSTRAINT chk_partner_orgs_status CHECK (status IN ('ONBOARDING','ACTIVE','SUSPENDED','DISABLED'))
);
CREATE UNIQUE INDEX uq_partner_orgs_county_type_name ON partner_orgs(county_id, type, name) WHERE deleted_at = 0;
CREATE INDEX idx_partner_orgs_county_type_status ON partner_orgs(county_id, type, status) WHERE deleted_at = 0;

CREATE TABLE partner_licenses (
    id            CHAR(26)     PRIMARY KEY,
    partner_org_id CHAR(26)    NOT NULL,
    type          VARCHAR(48)  NOT NULL,
    number_enc    TEXT         NOT NULL DEFAULT '',
    issuer        VARCHAR(128) NOT NULL DEFAULT '',
    file_id       CHAR(26),
    expires_at    BIGINT       NOT NULL DEFAULT 0,
    verified      BOOLEAN      NOT NULL DEFAULT FALSE,
    verified_at   BIGINT       NOT NULL DEFAULT 0,
    verified_by   CHAR(26)     NOT NULL DEFAULT '',
    created_at    BIGINT       NOT NULL,
    updated_at    BIGINT       NOT NULL,
    deleted_at    BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_partner_licenses_partner ON partner_licenses(partner_org_id) WHERE deleted_at = 0;
CREATE INDEX idx_partner_licenses_expires ON partner_licenses(expires_at) WHERE deleted_at = 0;

CREATE TABLE hospital_access_agreements (
    id               CHAR(26)    PRIMARY KEY,
    hospital_id      CHAR(26)    NOT NULL,
    partner_org_id   CHAR(26)    NOT NULL,
    contract_file_id CHAR(26),
    signed_at        BIGINT      NOT NULL DEFAULT 0,
    effective_from   BIGINT      NOT NULL DEFAULT 0,
    effective_to     BIGINT      NOT NULL DEFAULT 0,
    status           VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
    created_at       BIGINT      NOT NULL,
    updated_at       BIGINT      NOT NULL,
    deleted_at       BIGINT      NOT NULL DEFAULT 0
);
CREATE INDEX idx_hospital_access_hospital ON hospital_access_agreements(hospital_id) WHERE deleted_at = 0;
CREATE INDEX idx_hospital_access_partner ON hospital_access_agreements(partner_org_id) WHERE deleted_at = 0;

CREATE TABLE partner_vehicles (
    id                  CHAR(26)    PRIMARY KEY,
    partner_org_id      CHAR(26)    NOT NULL,
    plate_no            VARCHAR(16) NOT NULL,
    vehicle_type        VARCHAR(32) NOT NULL DEFAULT '',
    transport_cert_no   VARCHAR(64) NOT NULL DEFAULT '',
    insurance_expires_at BIGINT     NOT NULL DEFAULT 0,
    status              VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
    created_at          BIGINT      NOT NULL,
    updated_at          BIGINT      NOT NULL,
    deleted_at          BIGINT      NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_partner_vehicles_partner_plate ON partner_vehicles(partner_org_id, plate_no) WHERE deleted_at = 0;

CREATE TABLE partner_drivers (
    id                   CHAR(26)     PRIMARY KEY,
    partner_org_id       CHAR(26)     NOT NULL,
    name                 VARCHAR(64)  NOT NULL,
    license_no_enc       TEXT         NOT NULL DEFAULT '',
    qualification_no     VARCHAR(64)  NOT NULL DEFAULT '',
    qualified_expires_at BIGINT       NOT NULL DEFAULT 0,
    status               VARCHAR(16)  NOT NULL DEFAULT 'ACTIVE',
    created_at           BIGINT       NOT NULL,
    updated_at           BIGINT       NOT NULL,
    deleted_at           BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_partner_drivers_partner ON partner_drivers(partner_org_id) WHERE deleted_at = 0;

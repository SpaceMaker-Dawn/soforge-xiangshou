-- guard-care 000008_hospital_service_locations (hospital master data: the checkin geofence centre)
-- Spec: docs/数据库设计.md §2.2 (row extended in slice B) and §3.6. Read-only for the caregiver
-- slice: nothing in this batch writes hospitals, so a missing/zero coordinate means "fence not verifiable".

CREATE TABLE hospitals (
    id                  CHAR(26)         PRIMARY KEY,
    county_id           CHAR(26)         NOT NULL,
    name                VARCHAR(128)     NOT NULL,
    level               VARCHAR(32)      NOT NULL DEFAULT '',    -- 三级/二级/社区 等，展示用，不参与校验
    address             VARCHAR(255)     NOT NULL DEFAULT '',
    location_lat        DOUBLE PRECISION NOT NULL DEFAULT 0,     -- 围栏中心；0/0 = 未录入
    location_lng        DOUBLE PRECISION NOT NULL DEFAULT 0,
    access_agreement_id CHAR(26)         NOT NULL DEFAULT '',    -- hospital_access_agreements.id（表未建，先留空）
    status              VARCHAR(16)      NOT NULL DEFAULT 'ACTIVE',
    created_at          BIGINT           NOT NULL,
    updated_at          BIGINT           NOT NULL,
    deleted_at          BIGINT           NOT NULL DEFAULT 0,
    CONSTRAINT chk_hospitals_status CHECK (status IN ('ACTIVE', 'SUSPENDED'))
);

-- orders.hospital_name is free text; the fence resolves it by (county, name) among active rows,
-- so the pair must be unique per county or the centre would be ambiguous.
CREATE UNIQUE INDEX uq_hospitals_county_name_active ON hospitals(county_id, name) WHERE deleted_at = 0;
CREATE INDEX idx_hospitals_county_status ON hospitals(county_id, status) WHERE deleted_at = 0;

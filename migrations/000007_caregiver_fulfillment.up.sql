-- guard-care 000007_caregiver_fulfillment (caregiver app slice B: checkin / task items / handover / location batches)
-- Spec: docs/数据库设计.md §2.3 and §3.6. order_locations is append-only (no deleted_at);
-- retention 90 days per docs/数据库设计.md §5.

-- Fulfilment record: one active row per order (partial unique index, soft-delete aware).
CREATE TABLE service_records (
    id                  CHAR(26)         PRIMARY KEY,
    order_id            CHAR(26)         NOT NULL,
    caregiver_id        CHAR(26)         NOT NULL,               -- caregivers.id (profile), same identity as order_assignments.caregiver_id
    status              VARCHAR(24)      NOT NULL,               -- CHECKED_IN -> SUBMITTED
    checkin_at          BIGINT           NOT NULL DEFAULT 0,
    checkin_lat         DOUBLE PRECISION NOT NULL DEFAULT 0,     -- device report, kept as evidence
    checkin_lng         DOUBLE PRECISION NOT NULL DEFAULT 0,
    checkin_accuracy_m  INT              NOT NULL DEFAULT 0,
    checkin_distance_m  INT              NOT NULL DEFAULT 0,     -- server-computed; 0 = not computed (see fence_checked)
    fence_checked       BOOLEAN          NOT NULL DEFAULT FALSE, -- TRUE only when the 500m fence really was evaluated
    checkout_at         BIGINT           NOT NULL DEFAULT 0,     -- left empty in slice B (no departure report yet)
    tasks               JSONB            NOT NULL DEFAULT '[]'::jsonb, -- snapshot of service_skus.task_template plus done/note state
    note                VARCHAR(1000)    NOT NULL DEFAULT '',    -- task note for the whole order (TaskItemUpdateRequest.note)
    handover_note       VARCHAR(1000)    NOT NULL DEFAULT '',    -- handover form body (HandoverRequest.note)
    notify_way          VARCHAR(64)      NOT NULL DEFAULT '',    -- how the family was informed
    submitted_at        BIGINT           NOT NULL DEFAULT 0,     -- handover submitted (>0 == handoverSubmitted)
    family_confirmed_at BIGINT           NOT NULL DEFAULT 0,     -- written by the customer confirmation slice, read-only here
    created_at          BIGINT           NOT NULL,
    updated_at          BIGINT           NOT NULL,
    deleted_at          BIGINT           NOT NULL DEFAULT 0,
    CONSTRAINT chk_service_records_status CHECK (status IN ('CHECKED_IN', 'SUBMITTED'))
);

CREATE UNIQUE INDEX uq_service_records_order_active ON service_records(order_id) WHERE deleted_at = 0;
CREATE INDEX idx_service_records_caregiver_created ON service_records(caregiver_id, created_at DESC, id DESC) WHERE deleted_at = 0;

-- Service-period location track. recorded_at is the device sampling instant, received_at the server one.
CREATE TABLE order_locations (
    id           CHAR(26)         PRIMARY KEY,
    order_id     CHAR(26)         NOT NULL,
    record_id    CHAR(26)         NOT NULL DEFAULT '',           -- service_records.id
    caregiver_id CHAR(26)         NOT NULL,
    lat          DOUBLE PRECISION NOT NULL,
    lng          DOUBLE PRECISION NOT NULL,
    accuracy_m   INT              NOT NULL DEFAULT 0,
    recorded_at  BIGINT           NOT NULL,
    received_at  BIGINT           NOT NULL,
    created_at   BIGINT           NOT NULL
);

CREATE INDEX idx_order_locations_order_recorded ON order_locations(order_id, recorded_at DESC, id DESC);
-- Retention sweep: DELETE FROM order_locations WHERE recorded_at < <now - 90d>.
CREATE INDEX idx_order_locations_recorded_at ON order_locations(recorded_at);

-- The caregiver app reports SOS on the incident form; dropping it would lose an emergency signal.
ALTER TABLE incidents ADD COLUMN sos BOOLEAN NOT NULL DEFAULT FALSE;

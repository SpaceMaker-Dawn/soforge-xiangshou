-- guard-care 000012_incident_workflow (incident ticket workflow columns)
-- Spec: docs/数据库设计.md §3.8.3. One ALTER per column keeps the static schema lock parser simple.

ALTER TABLE incidents ADD COLUMN reporter_type VARCHAR(16) NOT NULL DEFAULT 'STAFF';
ALTER TABLE incidents ADD COLUMN frozen_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE incidents ADD COLUMN closed_by CHAR(26) NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN close_result VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN deduct_cents BIGINT NOT NULL DEFAULT 0;

CREATE INDEX idx_incidents_status_created ON incidents(status, created_at DESC, id DESC) WHERE deleted_at = 0;
CREATE INDEX idx_incidents_order ON incidents(order_id) WHERE deleted_at = 0;

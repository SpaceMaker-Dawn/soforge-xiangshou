DROP INDEX IF EXISTS idx_incidents_order;
DROP INDEX IF EXISTS idx_incidents_status_created;
ALTER TABLE incidents
    DROP COLUMN IF EXISTS deduct_cents,
    DROP COLUMN IF EXISTS close_result,
    DROP COLUMN IF EXISTS closed_by,
    DROP COLUMN IF EXISTS frozen_cents,
    DROP COLUMN IF EXISTS reporter_type;

-- guard-care 000006_caregiver_offer_flow (down)

DROP INDEX IF EXISTS idx_order_assignments_caregiver;

ALTER TABLE order_assignments
    DROP COLUMN IF EXISTS reject_reason,
    DROP COLUMN IF EXISTS rejected_at;

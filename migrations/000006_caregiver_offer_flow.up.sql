-- guard-care 000006_caregiver_offer_flow (caregiver app slice A: offers accept/reject + caregiver-scoped reads)
-- No new tables: caregiver auth reuses caregiver_accounts / refresh_tokens / login_logs (000001_init already
-- allows subject_type='CAREGIVER'), and idempotency_keys already allows actor_type='CAREGIVER' (000005).

-- Reject bookkeeping: /api/v1/caregiver/offers/:id/reject must keep the reason for back-office reassignment review.
ALTER TABLE order_assignments
    ADD COLUMN rejected_at   BIGINT       NOT NULL DEFAULT 0,
    ADD COLUMN reject_reason VARCHAR(200) NOT NULL DEFAULT '';

-- Caregiver read surface selects offers and tasks from order_assignments.caregiver_id (data isolation).
CREATE INDEX idx_order_assignments_caregiver ON order_assignments(caregiver_id, status, expires_at);

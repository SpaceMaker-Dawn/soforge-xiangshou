-- guard-care 000005_customer_order_flow (down)

DROP TABLE IF EXISTS idempotency_keys;

DROP INDEX IF EXISTS idx_orders_customer_status_created;

ALTER TABLE orders
    DROP COLUMN IF EXISTS checkin_distance_m,
    DROP COLUMN IF EXISTS review_tags,
    DROP COLUMN IF EXISTS review_text,
    DROP COLUMN IF EXISTS review_stars,
    DROP COLUMN IF EXISTS contract_version,
    DROP COLUMN IF EXISTS consent_version,
    DROP COLUMN IF EXISTS remark,
    DROP COLUMN IF EXISTS campus,
    DROP COLUMN IF EXISTS hospital_name,
    DROP COLUMN IF EXISTS patient_id;

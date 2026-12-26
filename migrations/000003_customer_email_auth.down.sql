-- guard-care 000003_customer_email_auth (down)

DROP INDEX IF EXISTS uq_users_email;

ALTER TABLE users
    DROP COLUMN IF EXISTS last_login_at,
    DROP COLUMN IF EXISTS locked_until,
    DROP COLUMN IF EXISTS failed_attempts,
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS email;

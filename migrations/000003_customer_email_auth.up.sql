-- guard-care 000003_customer_email_auth (customer email + password login slice)
-- ULID char(26) primary keys; Unix millisecond bigint timestamps; soft delete via deleted_at = 0.

ALTER TABLE users
    ADD COLUMN email           VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN password_hash   VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN failed_attempts INT          NOT NULL DEFAULT 0,
    ADD COLUMN locked_until    BIGINT       NOT NULL DEFAULT 0,
    ADD COLUMN last_login_at   BIGINT       NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX uq_users_email ON users(email) WHERE deleted_at = 0 AND email <> '';

-- guard-care 000004_staff_email_login (staff accounts sign in with username or email)
-- Email is stored trimmed + lower-cased; uniqueness is scoped to active (non-deleted) rows.

ALTER TABLE staff_users
    ADD COLUMN email VARCHAR(128) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX uq_staff_users_email ON staff_users(email) WHERE deleted_at = 0 AND email <> '';

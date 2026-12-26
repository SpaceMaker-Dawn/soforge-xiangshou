DROP INDEX IF EXISTS uq_staff_users_email;
ALTER TABLE staff_users DROP COLUMN IF EXISTS email;

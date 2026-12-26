-- guard-care 000009_caregiver_files DOWN
-- The FK is dropped before the table it points at. caregiver_credentials keeps its pre-existing
-- file_id column (this batch only added a constraint on it) and loses only `note`, the column that
-- 000009 itself introduced — reverting the batch means reverting it completely.

ALTER TABLE caregiver_credentials DROP CONSTRAINT IF EXISTS fk_caregiver_credentials_file;
DROP INDEX IF EXISTS uq_credentials_caregiver_file;
-- 本批唯一一次删列：note 只服务本迁移引入的资质提交端点，回退即整体撤销。
ALTER TABLE caregiver_credentials DROP COLUMN IF EXISTS note;
DROP TABLE IF EXISTS files;

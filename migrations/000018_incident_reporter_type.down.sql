-- guard-care 000018_incident_reporter_type rollback
-- 只撤本迁移加的东西：约束与列注释。回填后的 reporter_type 不回滚——它与代码写入值一致，回到 000012
-- 的形态（无约束、有 DEFAULT 'STAFF'）即可继续运行；要恢复回填前的历史值（96337ad 起一律是 'STAFF'）只能按备份还原，不属迁移职责。

ALTER TABLE incidents DROP CONSTRAINT IF EXISTS chk_incidents_reporter_type;

COMMENT ON COLUMN incidents.reporter_type IS NULL;

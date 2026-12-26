-- guard-care 000018_incident_reporter_type (评审 M5：上报来源必须是认证会话主体)
-- Spec: docs/数据库设计.md §3.8.3、AGENTS.md §6 的 actor 值域（STAFF/CUSTOMER/CAREGIVER/SYSTEM）。
--
-- 000012 加的 reporter_type 没有真实写入点：internal/modules/order/infrastructure 的 INSERT 自 96337ad
-- 起就把该列写成字面量 'STAFF'（连同 000012 的 DEFAULT 'STAFF' 一起被显式覆盖，且不随上报会话变化），
-- 于是陪护端上报、冻结了陪护员收益的工单在后台也一律显示成「员工上报」。代码侧改为按会话主体填列后，
-- 这里补两件事：
--   1) 回填历史行。上报入口只有两处——caregiver_fulfillment.go 的陪护端（caregiverActor）与
--      incident_service.go 的员工端（staffActor），且 ULID 主键跨表不撞，所以「reporter_id 命中
--      caregivers.id」是可证判定，不是猜测；其余无法由 id 判定的行（历史上只可能来自员工端）归 STAFF，
--      同时把 '' 这类域外值一并收进合法域，否则下一步 CHECK 会直接失败。
--   2) 用 CHECK 把值域钉在库侧，防止后续 INSERT 再写死或写偏（AGENTS.md §2.5 服务端硬校验）。

UPDATE incidents
   SET reporter_type = 'CAREGIVER'
 WHERE reporter_id IN (SELECT id FROM caregivers)
   AND reporter_type <> 'CAREGIVER';

UPDATE incidents
   SET reporter_type = 'STAFF'
 WHERE reporter_type NOT IN ('STAFF', 'CAREGIVER', 'CUSTOMER', 'SYSTEM');

ALTER TABLE incidents
    ADD CONSTRAINT chk_incidents_reporter_type
    CHECK (reporter_type IN ('STAFF', 'CAREGIVER', 'CUSTOMER', 'SYSTEM'));

COMMENT ON COLUMN incidents.reporter_type IS '上报来源的 actor 类型，取自会话主体（AGENTS.md §6 值域）；历史行由 000018 按 reporter_id 回填';

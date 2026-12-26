-- guard-care 000011_caregiver_admin (console caregiver slice: trainings / skills / penalties)
-- Spec: docs/数据库设计.md §3.8.2.

CREATE TABLE caregiver_trainings (
    id           CHAR(26)     PRIMARY KEY,
    caregiver_id CHAR(26)     NOT NULL,
    course       VARCHAR(128) NOT NULL DEFAULT '',
    passed_at    BIGINT       NOT NULL DEFAULT 0,
    score        INT          NOT NULL DEFAULT 0,
    file_id      CHAR(26),
    created_at   BIGINT       NOT NULL,
    updated_at   BIGINT       NOT NULL,
    deleted_at   BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_caregiver_trainings_caregiver ON caregiver_trainings(caregiver_id) WHERE deleted_at = 0;

CREATE TABLE caregiver_skills (
    id           CHAR(26)    PRIMARY KEY,
    caregiver_id CHAR(26)    NOT NULL,
    skill_code   VARCHAR(32) NOT NULL,
    level        VARCHAR(32) NOT NULL DEFAULT '',
    created_at   BIGINT      NOT NULL,
    updated_at   BIGINT      NOT NULL,
    deleted_at   BIGINT      NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uq_caregiver_skills_caregiver_code ON caregiver_skills(caregiver_id, skill_code) WHERE deleted_at = 0;

CREATE TABLE caregiver_penalties (
    id           CHAR(26)     PRIMARY KEY,
    caregiver_id CHAR(26)     NOT NULL,
    type         VARCHAR(32)  NOT NULL,
    reason       VARCHAR(500) NOT NULL DEFAULT '',
    order_id     CHAR(26)     NOT NULL DEFAULT '',
    effective_at BIGINT       NOT NULL DEFAULT 0,
    expires_at   BIGINT       NOT NULL DEFAULT 0,
    created_at   BIGINT       NOT NULL
);
CREATE INDEX idx_caregiver_penalties_caregiver ON caregiver_penalties(caregiver_id, created_at DESC);

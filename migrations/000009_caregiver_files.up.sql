-- guard-care 000009_caregiver_files (object registry that closes PRE-5: presign -> direct PUT -> complete)
-- Spec: docs/数据库设计.md §2.2 (files) / §3.7, docs/API契约与接口清单.md §2.6, docs/工程规范与约定.md §3.6.
-- RustFS stays a private bucket: nothing here stores a public URL, only the object key plus the
-- server-side verification outcome. `verified` means "complete confirmed the object exists with the
-- declared byte size and content type", never "a human approved the document".

CREATE TABLE files (
    id               CHAR(26)      PRIMARY KEY,
    object_key       VARCHAR(512)  NOT NULL,
    purpose          VARCHAR(32)   NOT NULL,
    owner_actor_type VARCHAR(16)   NOT NULL,
    owner_id         VARCHAR(32)   NOT NULL,
    content_type     VARCHAR(128)  NOT NULL,
    size_bytes       BIGINT        NOT NULL DEFAULT 0,
    verified         BOOLEAN       NOT NULL DEFAULT FALSE,
    status           VARCHAR(16)   NOT NULL DEFAULT 'PENDING',
    expires_at       BIGINT        NOT NULL DEFAULT 0,
    created_at       BIGINT        NOT NULL,
    updated_at       BIGINT        NOT NULL,
    deleted_at       BIGINT        NOT NULL DEFAULT 0,
    -- purpose 只登记服务端真的能签发与校验的用途；新增用途随端点一起加（只增不改义）
    CONSTRAINT chk_files_purpose CHECK (purpose IN ('CAREGIVER_CREDENTIAL')),
    CONSTRAINT chk_files_owner_actor_type CHECK (owner_actor_type IN ('STAFF', 'CUSTOMER', 'CAREGIVER', 'SYSTEM')),
    CONSTRAINT chk_files_status CHECK (status IN ('PENDING', 'ACTIVE', 'REJECTED', 'EXPIRED')),
    CONSTRAINT chk_files_size_range CHECK (size_bytes >= 0),
    -- 校验结论只能挂在已完成的对象上：PENDING/REJECTED/EXPIRED 行不得声称 verified=true
    CONSTRAINT chk_files_verified_status CHECK (verified = FALSE OR status = 'ACTIVE')
);

-- object_key is minted server-side from the row id, so it is unique among live rows; the index is also
-- the lookup path used by complete (the client only ever sends fileId, never the key).
CREATE UNIQUE INDEX uq_files_object_key ON files(object_key) WHERE deleted_at = 0;
-- 归属校验（presign/complete/资质读）都按 (actor_type, owner_id) 取行。
CREATE INDEX idx_files_owner_created ON files(owner_actor_type, owner_id, created_at DESC, id) WHERE deleted_at = 0;
-- 未完成的预签名行按到期时间扫（惰性：complete/新 presign 顺带把过期行改记 EXPIRED）。
CREATE INDEX idx_files_pending_expires ON files(expires_at) WHERE deleted_at = 0 AND status = 'PENDING';

-- PRE-5 的悬空引用闭合：caregiver_credentials.file_id 从「无主表可引」改为真外键。
-- 该列本就 nullable（000002:96），存量行全为 NULL，因此加约束不需要回填、不改列语义。
ALTER TABLE caregiver_credentials
    ADD CONSTRAINT fk_caregiver_credentials_file FOREIGN KEY (file_id) REFERENCES files (id);

-- POST /api/v1/caregiver/credentials 的提交备注（Android CredentialUpdateRequest.note）。
-- 只增列、带默认值：既有行与既有读写面（eligibility_repo.go 的显式列清单）不受影响。
-- 宽度取 VARCHAR(500) 而非 TEXT，与 §3.6 记下的既有约定一致（服务端按字符数硬拒，DB 侧留第二道界）。
ALTER TABLE caregiver_credentials
    ADD COLUMN note VARCHAR(500) NOT NULL DEFAULT '';

-- 同一张照片在同一陪护员名下只允许进一次审核队列（并发重复提交的最后防线）。
-- file_id 为 NULL 的既有行不受影响（Postgres 视 NULL 互不相等）。
CREATE UNIQUE INDEX uq_credentials_caregiver_file
    ON caregiver_credentials(caregiver_id, file_id) WHERE deleted_at = 0 AND file_id IS NOT NULL;

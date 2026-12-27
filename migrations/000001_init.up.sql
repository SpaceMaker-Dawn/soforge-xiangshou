-- guard-care 000001_init (最新版全量表初始化；2026-12-27 由 000001–000023 合并导出)
--
-- 结构来源：按序 apply 000001_init … 000023_order_hospital_county 后的 PostgreSQL 16 最终 schema
-- （pg_dump --schema-only 导出，并补回 ledger_accounts 图表种子与 COMMENT）。
-- 本文件为开发阶段的**唯一初始化脚本**：新库一次执行即可得到最新全部表/索引/约束/注释；
-- 旧的分批迁移（000002–000023）已移除，不在仓库保留。
-- 约束：ULID char(26) 主键；Unix 毫秒 bigint 时间戳；软删 deleted_at = 0；追加型表无 updated_at/deleted_at。

CREATE TABLE audit_logs (
    id character(26) NOT NULL,
    actor_type character varying(16) NOT NULL,
    actor_id character varying(32) NOT NULL,
    actor_name character varying(64) DEFAULT ''::character varying NOT NULL,
    action character varying(64) NOT NULL,
    resource character varying(48) NOT NULL,
    resource_id character varying(64) DEFAULT ''::character varying NOT NULL,
    county_id character(26) DEFAULT ''::bpchar NOT NULL,
    request_id character varying(64) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT audit_logs_actor_type_check CHECK (((actor_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying, 'SYSTEM'::character varying])::text[])))
);


--
-- Name: authorizations; Type: TABLE
--

CREATE TABLE authorizations (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    patient_id character(26) NOT NULL,
    customer_id character(26) NOT NULL,
    relation_code character varying(32) NOT NULL,
    relation_label character varying(32) DEFAULT ''::character varying NOT NULL,
    scope jsonb DEFAULT '[]'::jsonb NOT NULL,
    version character varying(32) NOT NULL,
    evidence jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) NOT NULL,
    signed_at bigint NOT NULL,
    expires_at bigint NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_authorizations_status CHECK (((status)::text = ANY ((ARRAY['SIGNED'::character varying, 'VOID'::character varying])::text[])))
);


--
-- Name: caregiver_accounts; Type: TABLE
--

CREATE TABLE caregiver_accounts (
    id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    phone_hash character(64) NOT NULL,
    phone_enc text NOT NULL,
    password_hash character varying(255) DEFAULT ''::character varying NOT NULL,
    status character varying(24) DEFAULT 'PENDING_ACTIVATION'::character varying NOT NULL,
    activated_at bigint DEFAULT 0 NOT NULL,
    last_login_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_caregiver_accounts_status CHECK (((status)::text = ANY ((ARRAY['PENDING_ACTIVATION'::character varying, 'ACTIVE'::character varying, 'SUSPENDED'::character varying, 'DISABLED'::character varying])::text[])))
);


--
-- Name: caregiver_credentials; Type: TABLE
--

CREATE TABLE caregiver_credentials (
    id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    type character varying(32) NOT NULL,
    number_enc text DEFAULT ''::text NOT NULL,
    issuer character varying(128) DEFAULT ''::character varying NOT NULL,
    level character varying(32) DEFAULT ''::character varying NOT NULL,
    file_id character(26),
    verified boolean DEFAULT false NOT NULL,
    verified_at bigint DEFAULT 0 NOT NULL,
    verified_by character(26),
    expires_at bigint NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    note character varying(500) DEFAULT ''::character varying NOT NULL
);


--
-- Name: caregiver_earnings; Type: TABLE
--

CREATE TABLE caregiver_earnings (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    county_id character(26) NOT NULL,
    gross_cents bigint NOT NULL,
    platform_fee_cents bigint NOT NULL,
    net_cents bigint NOT NULL,
    deducted_cents bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'ACCRUED'::character varying NOT NULL,
    available_at bigint NOT NULL,
    completed_at bigint NOT NULL,
    settlement_item_id character(26) DEFAULT ''::bpchar NOT NULL,
    frozen_reason character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_earnings_status CHECK (((status)::text = ANY ((ARRAY['ACCRUED'::character varying, 'FROZEN'::character varying, 'SETTLED'::character varying])::text[])))
);


--
-- Name: caregiver_penalties; Type: TABLE
--

CREATE TABLE caregiver_penalties (
    id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    type character varying(32) NOT NULL,
    reason character varying(500) DEFAULT ''::character varying NOT NULL,
    order_id character(26) DEFAULT ''::bpchar NOT NULL,
    effective_at bigint DEFAULT 0 NOT NULL,
    expires_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: caregiver_skills; Type: TABLE
--

CREATE TABLE caregiver_skills (
    id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    skill_code character varying(32) NOT NULL,
    level character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: caregiver_trainings; Type: TABLE
--

CREATE TABLE caregiver_trainings (
    id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    course character varying(128) DEFAULT ''::character varying NOT NULL,
    passed_at bigint DEFAULT 0 NOT NULL,
    score integer DEFAULT 0 NOT NULL,
    file_id character(26),
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: caregivers; Type: TABLE
--

CREATE TABLE caregivers (
    id character(26) NOT NULL,
    name character varying(64) NOT NULL,
    phone_enc text DEFAULT ''::text NOT NULL,
    phone_hash character(64) DEFAULT ''::bpchar NOT NULL,
    county_id character(26) NOT NULL,
    status character varying(24) DEFAULT 'ONBOARDING'::character varying NOT NULL,
    rating integer DEFAULT 0 NOT NULL,
    completed_orders integer DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: consent_records; Type: TABLE
--

CREATE TABLE consent_records (
    id character(26) NOT NULL,
    subject_id character(26) NOT NULL,
    subject_type character varying(16) DEFAULT 'CUSTOMER'::character varying NOT NULL,
    template_code character varying(48) NOT NULL,
    template_version character varying(24) NOT NULL,
    channel character varying(16) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    device character varying(128) DEFAULT ''::character varying NOT NULL,
    evidence jsonb DEFAULT '{}'::jsonb NOT NULL,
    signed_at bigint NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: contract_instances; Type: TABLE
--

CREATE TABLE contract_instances (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    template_code character varying(48) NOT NULL,
    template_version character varying(24) NOT NULL,
    customer_id character(26) DEFAULT ''::bpchar NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    signed_at bigint DEFAULT 0 NOT NULL,
    sign_channel character varying(16) DEFAULT ''::character varying NOT NULL,
    evidence jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: contract_templates; Type: TABLE
--

CREATE TABLE contract_templates (
    id character(26) NOT NULL,
    code character varying(48) NOT NULL,
    name character varying(128) NOT NULL,
    version character varying(24) NOT NULL,
    scene character varying(128) DEFAULT ''::character varying NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    file_id character(26),
    status character varying(16) DEFAULT 'DRAFT'::character varying NOT NULL,
    effective_from bigint DEFAULT 0 NOT NULL,
    published_at bigint DEFAULT 0 NOT NULL,
    published_by character(26) DEFAULT ''::bpchar NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_contract_templates_status CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'PUBLISHED'::character varying, 'ARCHIVED'::character varying])::text[])))
);


--
-- Name: counties; Type: TABLE
--

CREATE TABLE counties (
    id character(26) NOT NULL,
    code character varying(32) NOT NULL,
    name character varying(64) NOT NULL,
    province character varying(32) DEFAULT ''::character varying NOT NULL,
    city character varying(32) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: customers; Type: TABLE
--

CREATE TABLE customers (
    id character(26) NOT NULL,
    user_id character(26) DEFAULT ''::bpchar NOT NULL,
    name character varying(64) NOT NULL,
    phone_enc text DEFAULT ''::text NOT NULL,
    phone_hash character(64) DEFAULT ''::bpchar NOT NULL,
    county_id character(26) NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: data_access_logs; Type: TABLE
--

CREATE TABLE data_access_logs (
    id character(26) NOT NULL,
    actor_type character varying(16) NOT NULL,
    actor_id character varying(32) NOT NULL,
    actor_name character varying(64) DEFAULT ''::character varying NOT NULL,
    resource character varying(48) NOT NULL,
    resource_id character varying(64) DEFAULT ''::character varying NOT NULL,
    purpose character varying(128) DEFAULT ''::character varying NOT NULL,
    fields jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT data_access_logs_actor_type_check CHECK (((actor_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying, 'SYSTEM'::character varying])::text[])))
);


--
-- Name: files; Type: TABLE
--

CREATE TABLE files (
    id character(26) NOT NULL,
    object_key character varying(512) NOT NULL,
    purpose character varying(32) NOT NULL,
    owner_actor_type character varying(16) NOT NULL,
    owner_id character varying(32) NOT NULL,
    content_type character varying(128) NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    verified boolean DEFAULT false NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    expires_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_files_owner_actor_type CHECK (((owner_actor_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying, 'SYSTEM'::character varying])::text[]))),
    CONSTRAINT chk_files_purpose CHECK (((purpose)::text = 'CAREGIVER_CREDENTIAL'::text)),
    CONSTRAINT chk_files_size_range CHECK ((size_bytes >= 0)),
    CONSTRAINT chk_files_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'ACTIVE'::character varying, 'REJECTED'::character varying, 'EXPIRED'::character varying])::text[]))),
    CONSTRAINT chk_files_verified_status CHECK (((verified = false) OR ((status)::text = 'ACTIVE'::text)))
);


--
-- Name: hospital_access_agreements; Type: TABLE
--

CREATE TABLE hospital_access_agreements (
    id character(26) NOT NULL,
    hospital_id character(26) NOT NULL,
    partner_org_id character(26) NOT NULL,
    contract_file_id character(26),
    signed_at bigint DEFAULT 0 NOT NULL,
    effective_from bigint DEFAULT 0 NOT NULL,
    effective_to bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: hospitals; Type: TABLE
--

CREATE TABLE hospitals (
    id character(26) NOT NULL,
    county_id character(26) NOT NULL,
    name character varying(128) NOT NULL,
    level character varying(32) DEFAULT ''::character varying NOT NULL,
    address character varying(255) DEFAULT ''::character varying NOT NULL,
    location_lat double precision DEFAULT 0 NOT NULL,
    location_lng double precision DEFAULT 0 NOT NULL,
    access_agreement_id character(26) DEFAULT ''::bpchar NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_hospitals_status CHECK (((status)::text = ANY ((ARRAY['ACTIVE'::character varying, 'SUSPENDED'::character varying])::text[])))
);


--
-- Name: idempotency_keys; Type: TABLE
--

CREATE TABLE idempotency_keys (
    id character(26) NOT NULL,
    actor_type character varying(16) NOT NULL,
    actor_id character(26) NOT NULL,
    route character varying(128) NOT NULL,
    idem_key character varying(128) NOT NULL,
    request_hash character(64) NOT NULL,
    response_status integer DEFAULT 0 NOT NULL,
    response_body jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    expires_at bigint NOT NULL,
    CONSTRAINT idempotency_keys_actor_type_check CHECK (((actor_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying, 'SYSTEM'::character varying])::text[])))
);


--
-- Name: incidents; Type: TABLE
--

CREATE TABLE incidents (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    reporter_id character(26) NOT NULL,
    type character varying(32) NOT NULL,
    severity character varying(16) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    status character varying(24) DEFAULT 'OPEN'::character varying NOT NULL,
    resolution text DEFAULT ''::text NOT NULL,
    closed_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    sos boolean DEFAULT false NOT NULL,
    reporter_type character varying(16) DEFAULT 'STAFF'::character varying NOT NULL,
    frozen_cents bigint DEFAULT 0 NOT NULL,
    closed_by character(26) DEFAULT ''::bpchar NOT NULL,
    close_result character varying(16) DEFAULT ''::character varying NOT NULL,
    deduct_cents bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_incidents_reporter_type CHECK (((reporter_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CAREGIVER'::character varying, 'CUSTOMER'::character varying, 'SYSTEM'::character varying])::text[])))
);


--
-- Name: COLUMN incidents.reporter_type; Type: COMMENT
--

COMMENT ON COLUMN incidents.reporter_type IS '上报来源的 actor 类型，取自会话主体（AGENTS.md §6 值域）；历史行由 000018 按 reporter_id 回填';


--
-- Name: ledger_accounts; Type: TABLE
--

CREATE TABLE ledger_accounts (
    id character(26) NOT NULL,
    code character varying(48) NOT NULL,
    name character varying(64) NOT NULL,
    type character varying(16) NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: ledger_entries; Type: TABLE
--

CREATE TABLE ledger_entries (
    id character(26) NOT NULL,
    order_id character(26) DEFAULT ''::bpchar NOT NULL,
    account_code character varying(48) NOT NULL,
    direction character(1) NOT NULL,
    amount_cents bigint NOT NULL,
    biz_type character varying(32) NOT NULL,
    ref_id character(26) DEFAULT ''::bpchar NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT chk_ledger_amount CHECK ((amount_cents > 0)),
    CONSTRAINT chk_ledger_direction CHECK ((direction = ANY (ARRAY['D'::bpchar, 'C'::bpchar])))
);


--
-- Name: login_logs; Type: TABLE
--

CREATE TABLE login_logs (
    id character(26) NOT NULL,
    subject_type character varying(16) NOT NULL,
    subject_id character(26) DEFAULT ''::bpchar NOT NULL,
    channel character varying(16) NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    user_agent character varying(255) DEFAULT ''::character varying NOT NULL,
    success boolean DEFAULT false NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT login_logs_subject_type_check CHECK (((subject_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying])::text[])))
);


--
-- Name: order_assignments; Type: TABLE
--

CREATE TABLE order_assignments (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    status character varying(16) DEFAULT 'OFFERED'::character varying NOT NULL,
    offered_at bigint NOT NULL,
    expires_at bigint NOT NULL,
    accepted_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    rejected_at bigint DEFAULT 0 NOT NULL,
    reject_reason character varying(200) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT chk_order_assignments_status CHECK (((status)::text = ANY ((ARRAY['OFFERED'::character varying, 'ACCEPTED'::character varying, 'REJECTED'::character varying, 'EXPIRED'::character varying, 'CANCELLED'::character varying])::text[])))
);


--
-- Name: order_items; Type: TABLE
--

CREATE TABLE order_items (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    sku_code character varying(32) NOT NULL,
    name character varying(64) NOT NULL,
    quantity integer DEFAULT 1 NOT NULL,
    unit_price_cents bigint DEFAULT 0 NOT NULL,
    amount_cents bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: order_locations; Type: TABLE
--

CREATE TABLE order_locations (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    record_id character(26) DEFAULT ''::bpchar NOT NULL,
    caregiver_id character(26) NOT NULL,
    lat double precision NOT NULL,
    lng double precision NOT NULL,
    accuracy_m integer DEFAULT 0 NOT NULL,
    recorded_at bigint NOT NULL,
    received_at bigint NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: order_no_counters; Type: TABLE
--

CREATE TABLE order_no_counters (
    prefix character varying(24) NOT NULL,
    last_seq bigint DEFAULT 0 NOT NULL
);


--
-- Name: order_patient_snapshots; Type: TABLE
--

CREATE TABLE order_patient_snapshots (
    order_id character(26) NOT NULL,
    patient_id character(26) DEFAULT ''::bpchar NOT NULL,
    snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: order_price_snapshots; Type: TABLE
--

CREATE TABLE order_price_snapshots (
    order_id character(26) NOT NULL,
    price_book_id character(26) NOT NULL,
    price_book_version character varying(24) NOT NULL,
    snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: order_status_logs; Type: TABLE
--

CREATE TABLE order_status_logs (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    from_status character varying(24) DEFAULT ''::character varying NOT NULL,
    to_status character varying(24) NOT NULL,
    operator_type character varying(16) NOT NULL,
    operator_id character varying(32) DEFAULT ''::character varying NOT NULL,
    operator_name character varying(64) DEFAULT ''::character varying NOT NULL,
    channel character varying(16) DEFAULT ''::character varying NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    request_id character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT order_status_logs_operator_type_check CHECK (((operator_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying, 'SYSTEM'::character varying])::text[])))
);


--
-- Name: orders; Type: TABLE
--

CREATE TABLE orders (
    id character(26) NOT NULL,
    order_no character varying(32) NOT NULL,
    customer_id character(26) NOT NULL,
    county_id character(26) NOT NULL,
    sku_code character varying(32) NOT NULL,
    category character varying(24) NOT NULL,
    status character varying(24) NOT NULL,
    payment_status character varying(24) NOT NULL,
    total_cents bigint DEFAULT 0 NOT NULL,
    paid_cents bigint DEFAULT 0 NOT NULL,
    refunded_cents bigint DEFAULT 0 NOT NULL,
    scheduled_start_at bigint NOT NULL,
    scheduled_end_at bigint NOT NULL,
    actual_checkin_at bigint DEFAULT 0 NOT NULL,
    actual_checkout_at bigint DEFAULT 0 NOT NULL,
    version integer DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    patient_id character(26) DEFAULT ''::bpchar NOT NULL,
    hospital_name character varying(128) DEFAULT ''::character varying NOT NULL,
    campus character varying(64) DEFAULT '门诊楼'::character varying NOT NULL,
    remark character varying(255) DEFAULT ''::character varying NOT NULL,
    consent_version character varying(32) DEFAULT ''::character varying NOT NULL,
    contract_version character varying(32) DEFAULT ''::character varying NOT NULL,
    review_stars integer DEFAULT 0 NOT NULL,
    review_text character varying(1000) DEFAULT ''::character varying NOT NULL,
    review_tags jsonb DEFAULT '[]'::jsonb NOT NULL,
    checkin_distance_m integer DEFAULT 0 NOT NULL,
    hospital_id character(26) DEFAULT ''::bpchar NOT NULL,
    hospital_county_id character(26) DEFAULT ''::bpchar NOT NULL,
    CONSTRAINT chk_orders_status CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'PENDING_PAY'::character varying, 'PAID'::character varying, 'DISPATCHING'::character varying, 'ASSIGNED'::character varying, 'ACCEPTED'::character varying, 'EN_ROUTE'::character varying, 'IN_SERVICE'::character varying, 'PENDING_CONFIRM'::character varying, 'COMPLETED'::character varying, 'CANCELLED'::character varying, 'REFUNDING'::character varying, 'REFUNDED'::character varying, 'AFTER_SALES'::character varying])::text[])))
);


--
-- Name: outbox_events; Type: TABLE
--

CREATE TABLE outbox_events (
    id character(26) NOT NULL,
    aggregate_type character varying(48) NOT NULL,
    aggregate_id character(26) NOT NULL,
    event_type character varying(64) NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    available_at bigint NOT NULL,
    published_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT chk_outbox_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'PUBLISHED'::character varying, 'FAILED'::character varying])::text[])))
);


--
-- Name: partner_drivers; Type: TABLE
--

CREATE TABLE partner_drivers (
    id character(26) NOT NULL,
    partner_org_id character(26) NOT NULL,
    name character varying(64) NOT NULL,
    license_no_enc text DEFAULT ''::text NOT NULL,
    qualification_no character varying(64) DEFAULT ''::character varying NOT NULL,
    qualified_expires_at bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: partner_licenses; Type: TABLE
--

CREATE TABLE partner_licenses (
    id character(26) NOT NULL,
    partner_org_id character(26) NOT NULL,
    type character varying(48) NOT NULL,
    number_enc text DEFAULT ''::text NOT NULL,
    issuer character varying(128) DEFAULT ''::character varying NOT NULL,
    file_id character(26),
    expires_at bigint DEFAULT 0 NOT NULL,
    verified boolean DEFAULT false NOT NULL,
    verified_at bigint DEFAULT 0 NOT NULL,
    verified_by character(26) DEFAULT ''::bpchar NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: partner_orgs; Type: TABLE
--

CREATE TABLE partner_orgs (
    id character(26) NOT NULL,
    county_id character(26) NOT NULL,
    type character varying(16) NOT NULL,
    name character varying(128) NOT NULL,
    contact_enc text DEFAULT ''::text NOT NULL,
    status character varying(16) DEFAULT 'ONBOARDING'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_partner_orgs_status CHECK (((status)::text = ANY ((ARRAY['ONBOARDING'::character varying, 'ACTIVE'::character varying, 'SUSPENDED'::character varying, 'DISABLED'::character varying])::text[]))),
    CONSTRAINT chk_partner_orgs_type CHECK (((type)::text = ANY ((ARRAY['HOSPITAL'::character varying, 'TRANSPORT'::character varying, 'FOOD'::character varying, 'CARE_COMPANY'::character varying])::text[])))
);


--
-- Name: partner_vehicles; Type: TABLE
--

CREATE TABLE partner_vehicles (
    id character(26) NOT NULL,
    partner_org_id character(26) NOT NULL,
    plate_no character varying(16) NOT NULL,
    vehicle_type character varying(32) DEFAULT ''::character varying NOT NULL,
    transport_cert_no character varying(64) DEFAULT ''::character varying NOT NULL,
    insurance_expires_at bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: patient_invitations; Type: TABLE
--

CREATE TABLE patient_invitations (
    id character(26) NOT NULL,
    patient_id character(26) NOT NULL,
    inviter_customer_id character(26) NOT NULL,
    code_hash character(64) NOT NULL,
    expires_at bigint NOT NULL,
    status character varying(16) NOT NULL,
    accepted_by character(26) DEFAULT ''::bpchar NOT NULL,
    accepted_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_patient_invitations_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'ACCEPTED'::character varying, 'EXPIRED'::character varying, 'REVOKED'::character varying])::text[])))
);


--
-- Name: patient_relations; Type: TABLE
--

CREATE TABLE patient_relations (
    id character(26) NOT NULL,
    patient_id character(26) NOT NULL,
    customer_id character(26) NOT NULL,
    relation_code character varying(32) NOT NULL,
    relation_label character varying(32) DEFAULT ''::character varying NOT NULL,
    role character varying(16) NOT NULL,
    status character varying(16) NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    invited_by character(26) DEFAULT ''::bpchar NOT NULL,
    joined_at bigint DEFAULT 0 NOT NULL,
    left_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_patient_relations_code CHECK (((relation_code)::text = ANY ((ARRAY['FATHER'::character varying, 'MOTHER'::character varying, 'SPOUSE_FATHER'::character varying, 'SPOUSE_MOTHER'::character varying, 'SPOUSE'::character varying, 'CHILD'::character varying, 'OTHER_RELATIVE'::character varying])::text[]))),
    CONSTRAINT chk_patient_relations_role CHECK (((role)::text = ANY ((ARRAY['OWNER'::character varying, 'MEMBER'::character varying])::text[]))),
    CONSTRAINT chk_patient_relations_status CHECK (((status)::text = ANY ((ARRAY['INVITED'::character varying, 'ACTIVE'::character varying, 'EXITED'::character varying, 'REMOVED'::character varying])::text[])))
);


--
-- Name: patient_sensitive; Type: TABLE
--

CREATE TABLE patient_sensitive (
    patient_id character(26) NOT NULL,
    sensitive_enc bytea NOT NULL,
    key_version integer DEFAULT 1 NOT NULL,
    updated_by character(26) DEFAULT ''::bpchar NOT NULL,
    updated_at bigint NOT NULL
);


--
-- Name: patients; Type: TABLE
--

CREATE TABLE patients (
    id character(26) NOT NULL,
    customer_id character(26) NOT NULL,
    name character varying(64) NOT NULL,
    gender character varying(8) DEFAULT ''::character varying NOT NULL,
    birth_year integer DEFAULT 0 NOT NULL,
    county_id character(26) NOT NULL,
    default_hospital_id character(26) DEFAULT ''::bpchar NOT NULL,
    risk_level character varying(16) DEFAULT 'NORMAL'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    care_note character varying(255) DEFAULT ''::character varying NOT NULL
);


--
-- Name: payment_channel_configs; Type: TABLE
--

CREATE TABLE payment_channel_configs (
    id character(26) NOT NULL,
    channel character varying(16) NOT NULL,
    env character varying(16) NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    merchant_id character varying(64) DEFAULT ''::character varying NOT NULL,
    app_id character varying(64) DEFAULT ''::character varying NOT NULL,
    trade_types jsonb DEFAULT '[]'::jsonb NOT NULL,
    cert_serial_no character varying(128) DEFAULT ''::character varying NOT NULL,
    secrets_enc jsonb DEFAULT '{}'::jsonb NOT NULL,
    notify_url character varying(255) DEFAULT ''::character varying NOT NULL,
    last_validated_at bigint DEFAULT 0 NOT NULL,
    last_validate_ok boolean DEFAULT false NOT NULL,
    sandbox_verified_at bigint DEFAULT 0 NOT NULL,
    version integer DEFAULT 0 NOT NULL,
    updated_by character(26) DEFAULT ''::bpchar NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_payment_channel CHECK (((channel)::text = ANY ((ARRAY['WECHAT'::character varying, 'ALIPAY'::character varying])::text[]))),
    CONSTRAINT chk_payment_env CHECK (((env)::text = ANY ((ARRAY['SANDBOX'::character varying, 'PRODUCTION'::character varying])::text[])))
);


--
-- Name: payment_orders; Type: TABLE
--

CREATE TABLE payment_orders (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    out_trade_no character varying(64) NOT NULL,
    channel character varying(16) NOT NULL,
    trade_type character varying(16) DEFAULT 'APP'::character varying NOT NULL,
    env character varying(16) DEFAULT 'PRODUCTION'::character varying NOT NULL,
    amount_cents bigint NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    prepay_id character varying(128) DEFAULT ''::character varying NOT NULL,
    pay_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    transaction_id character varying(128) DEFAULT ''::character varying NOT NULL,
    paid_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_payment_orders_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'SUCCESS'::character varying, 'CLOSED'::character varying, 'REFUNDING'::character varying, 'REFUNDED'::character varying])::text[])))
);


--
-- Name: payment_reconciliation; Type: TABLE
--

CREATE TABLE payment_reconciliation (
    id character(26) NOT NULL,
    channel character varying(16) NOT NULL,
    env character varying(16) NOT NULL,
    bill_date character varying(10) NOT NULL,
    status character varying(24) DEFAULT 'BALANCED'::character varying NOT NULL,
    diff_count integer DEFAULT 0 NOT NULL,
    summary jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: payment_txns; Type: TABLE
--

CREATE TABLE payment_txns (
    id character(26) NOT NULL,
    payment_order_id character(26) NOT NULL,
    out_trade_no character varying(64) NOT NULL,
    transaction_id character varying(128) NOT NULL,
    channel character varying(16) NOT NULL,
    amount_cents bigint NOT NULL,
    raw jsonb DEFAULT '{}'::jsonb NOT NULL,
    verified boolean DEFAULT false NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: platform_fee_settings; Type: TABLE
--

CREATE TABLE platform_fee_settings (
    id character(26) NOT NULL,
    platform_fee_bps integer NOT NULL,
    note character varying(255) DEFAULT ''::character varying NOT NULL,
    updated_by character(26) DEFAULT ''::bpchar NOT NULL,
    active_key smallint DEFAULT 1 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_platform_fee_active_key CHECK ((active_key = 1)),
    CONSTRAINT chk_platform_fee_bps CHECK (((platform_fee_bps >= 0) AND (platform_fee_bps < 10000)))
);


--
-- Name: COLUMN platform_fee_settings.platform_fee_bps; Type: COMMENT
--

COMMENT ON COLUMN platform_fee_settings.platform_fee_bps IS '平台抽成基点（bps），10000=100%，取值 0~9999；计提公式 platform_fee_cents = (gross_cents * bps + 5000) / 10000';


--
-- Name: COLUMN platform_fee_settings.updated_by; Type: COMMENT
--

COMMENT ON COLUMN platform_fee_settings.updated_by IS '调整人 staff_users.id；000001 起的首次 seed 由 cmd/bootstrap 写入，留空表示系统初始化';


--
-- Name: COLUMN platform_fee_settings.active_key; Type: COMMENT
--

COMMENT ON COLUMN platform_fee_settings.active_key IS '恒为 1：配合 uq_platform_fee_active 使全表至多一条 deleted_at=0 的活行';


--
-- Name: price_book_items; Type: TABLE
--

CREATE TABLE price_book_items (
    id character(26) NOT NULL,
    price_book_id character(26) NOT NULL,
    sku_code character varying(32) NOT NULL,
    price_cents bigint NOT NULL,
    included jsonb DEFAULT '[]'::jsonb NOT NULL,
    excluded jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT price_book_items_price_cents_check CHECK ((price_cents >= 0))
);


--
-- Name: price_books; Type: TABLE
--

CREATE TABLE price_books (
    id character(26) NOT NULL,
    county_id character(26) NOT NULL,
    version character varying(24) NOT NULL,
    status character varying(16) DEFAULT 'DRAFT'::character varying NOT NULL,
    effective_from bigint DEFAULT 0 NOT NULL,
    published_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_price_books_status CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'PUBLISHED'::character varying, 'ARCHIVED'::character varying])::text[])))
);


--
-- Name: refresh_tokens; Type: TABLE
--

CREATE TABLE refresh_tokens (
    id character(26) NOT NULL,
    subject_type character varying(16) NOT NULL,
    subject_id character(26) NOT NULL,
    token_hash character(64) NOT NULL,
    expires_at bigint NOT NULL,
    revoked_at bigint DEFAULT 0 NOT NULL,
    replaced_by_id character(26) DEFAULT ''::bpchar NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    user_agent character varying(255) DEFAULT ''::character varying NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT refresh_tokens_subject_type_check CHECK (((subject_type)::text = ANY ((ARRAY['STAFF'::character varying, 'CUSTOMER'::character varying, 'CAREGIVER'::character varying])::text[])))
);


--
-- Name: refund_orders; Type: TABLE
--

CREATE TABLE refund_orders (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    payment_order_id character(26) NOT NULL,
    refund_no character varying(64) NOT NULL,
    channel character varying(16) NOT NULL,
    amount_cents bigint NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    refund_id character varying(128) DEFAULT ''::character varying NOT NULL,
    refunded_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_refund_orders_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'SUCCESS'::character varying, 'FAILED'::character varying])::text[])))
);


--
-- Name: service_records; Type: TABLE
--

CREATE TABLE service_records (
    id character(26) NOT NULL,
    order_id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    status character varying(24) NOT NULL,
    checkin_at bigint DEFAULT 0 NOT NULL,
    checkin_lat double precision DEFAULT 0 NOT NULL,
    checkin_lng double precision DEFAULT 0 NOT NULL,
    checkin_accuracy_m integer DEFAULT 0 NOT NULL,
    checkin_distance_m integer DEFAULT 0 NOT NULL,
    fence_checked boolean DEFAULT false NOT NULL,
    checkout_at bigint DEFAULT 0 NOT NULL,
    tasks jsonb DEFAULT '[]'::jsonb NOT NULL,
    note character varying(1000) DEFAULT ''::character varying NOT NULL,
    handover_note character varying(1000) DEFAULT ''::character varying NOT NULL,
    notify_way character varying(64) DEFAULT ''::character varying NOT NULL,
    submitted_at bigint DEFAULT 0 NOT NULL,
    family_confirmed_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_service_records_status CHECK (((status)::text = ANY ((ARRAY['CHECKED_IN'::character varying, 'SUBMITTED'::character varying])::text[])))
);


--
-- Name: service_skus; Type: TABLE
--

CREATE TABLE service_skus (
    id character(26) NOT NULL,
    code character varying(32) NOT NULL,
    category character varying(24) NOT NULL,
    name character varying(64) NOT NULL,
    description character varying(255) DEFAULT ''::character varying NOT NULL,
    unit character varying(16) DEFAULT '次'::character varying NOT NULL,
    task_template jsonb DEFAULT '[]'::jsonb NOT NULL,
    requires_care_aide boolean DEFAULT false NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: settlement_batches; Type: TABLE
--

CREATE TABLE settlement_batches (
    id character(26) NOT NULL,
    batch_no character varying(32) NOT NULL,
    county_id character(26) NOT NULL,
    period_start bigint NOT NULL,
    period_end bigint NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    total_cents bigint DEFAULT 0 NOT NULL,
    item_count integer DEFAULT 0 NOT NULL,
    created_by character(26) DEFAULT ''::bpchar NOT NULL,
    paid_at bigint DEFAULT 0 NOT NULL,
    payout_ref character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_settlement_batches_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'PAID'::character varying])::text[])))
);


--
-- Name: settlement_items; Type: TABLE
--

CREATE TABLE settlement_items (
    id character(26) NOT NULL,
    batch_id character(26) NOT NULL,
    caregiver_id character(26) NOT NULL,
    amount_cents bigint NOT NULL,
    item_count integer DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'PENDING'::character varying NOT NULL,
    payout_ref character varying(64) DEFAULT ''::character varying NOT NULL,
    paid_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_settlement_items_status CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'PAID'::character varying])::text[])))
);


--
-- Name: staff_users; Type: TABLE
--

CREATE TABLE staff_users (
    id character(26) NOT NULL,
    username character varying(64) NOT NULL,
    password_hash character varying(255) NOT NULL,
    name character varying(64) NOT NULL,
    phone_enc text DEFAULT ''::text NOT NULL,
    phone_hash character(64) DEFAULT ''::bpchar NOT NULL,
    county_id character(26),
    mfa_enabled boolean DEFAULT false NOT NULL,
    mfa_secret_enc text DEFAULT ''::text NOT NULL,
    mfa_bound_at bigint DEFAULT 0 NOT NULL,
    is_builtin boolean DEFAULT false NOT NULL,
    must_change_password boolean DEFAULT false NOT NULL,
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until bigint DEFAULT 0 NOT NULL,
    password_changed_at bigint DEFAULT 0 NOT NULL,
    last_login_at bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    email character varying(128) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT chk_staff_users_status CHECK (((status)::text = ANY ((ARRAY['ACTIVE'::character varying, 'SUSPENDED'::character varying, 'DISABLED'::character varying])::text[])))
);


--
-- Name: surcharge_rules; Type: TABLE
--

CREATE TABLE surcharge_rules (
    id character(26) NOT NULL,
    price_book_id character(26) NOT NULL,
    type character varying(32) NOT NULL,
    value_bps integer DEFAULT 0 NOT NULL,
    flat_cents bigint DEFAULT 0 NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_surcharge_rules_type CHECK (((type)::text = ANY ((ARRAY['NIGHT_EMERGENCY'::character varying, 'HOLIDAY'::character varying, 'OVERTIME'::character varying, 'CROSS_COUNTY'::character varying])::text[])))
);


--
-- Name: system_actors; Type: TABLE
--

CREATE TABLE system_actors (
    code character varying(32) NOT NULL,
    name character varying(64) NOT NULL,
    description character varying(255) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    CONSTRAINT chk_system_actors_status CHECK (((status)::text = ANY ((ARRAY['ACTIVE'::character varying, 'DISABLED'::character varying])::text[])))
);


--
-- Name: users; Type: TABLE
--

CREATE TABLE users (
    id character(26) NOT NULL,
    phone_hash character(64) DEFAULT ''::bpchar NOT NULL,
    phone_enc text DEFAULT ''::text NOT NULL,
    wechat_openid character varying(128) DEFAULT ''::character varying NOT NULL,
    wechat_unionid character varying(128) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    deleted_at bigint DEFAULT 0 NOT NULL,
    email character varying(128) DEFAULT ''::character varying NOT NULL,
    password_hash character varying(255) DEFAULT ''::character varying NOT NULL,
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until bigint DEFAULT 0 NOT NULL,
    last_login_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: webhook_events; Type: TABLE
--

CREATE TABLE webhook_events (
    id character(26) NOT NULL,
    channel character varying(16) NOT NULL,
    event_type character varying(64) DEFAULT ''::character varying NOT NULL,
    event_key character varying(128) NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'RECEIVED'::character varying NOT NULL,
    processed_at bigint DEFAULT 0 NOT NULL,
    created_at bigint NOT NULL
);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: authorizations authorizations_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY authorizations
    ADD CONSTRAINT authorizations_pkey PRIMARY KEY (id);


--
-- Name: caregiver_accounts caregiver_accounts_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_accounts
    ADD CONSTRAINT caregiver_accounts_pkey PRIMARY KEY (id);


--
-- Name: caregiver_credentials caregiver_credentials_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_credentials
    ADD CONSTRAINT caregiver_credentials_pkey PRIMARY KEY (id);


--
-- Name: caregiver_earnings caregiver_earnings_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_earnings
    ADD CONSTRAINT caregiver_earnings_pkey PRIMARY KEY (id);


--
-- Name: caregiver_penalties caregiver_penalties_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_penalties
    ADD CONSTRAINT caregiver_penalties_pkey PRIMARY KEY (id);


--
-- Name: caregiver_skills caregiver_skills_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_skills
    ADD CONSTRAINT caregiver_skills_pkey PRIMARY KEY (id);


--
-- Name: caregiver_trainings caregiver_trainings_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregiver_trainings
    ADD CONSTRAINT caregiver_trainings_pkey PRIMARY KEY (id);


--
-- Name: caregivers caregivers_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY caregivers
    ADD CONSTRAINT caregivers_pkey PRIMARY KEY (id);


--
-- Name: consent_records consent_records_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY consent_records
    ADD CONSTRAINT consent_records_pkey PRIMARY KEY (id);


--
-- Name: contract_instances contract_instances_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY contract_instances
    ADD CONSTRAINT contract_instances_pkey PRIMARY KEY (id);


--
-- Name: contract_templates contract_templates_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY contract_templates
    ADD CONSTRAINT contract_templates_pkey PRIMARY KEY (id);


--
-- Name: counties counties_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY counties
    ADD CONSTRAINT counties_pkey PRIMARY KEY (id);


--
-- Name: customers customers_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY customers
    ADD CONSTRAINT customers_pkey PRIMARY KEY (id);


--
-- Name: data_access_logs data_access_logs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY data_access_logs
    ADD CONSTRAINT data_access_logs_pkey PRIMARY KEY (id);


--
-- Name: files files_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY files
    ADD CONSTRAINT files_pkey PRIMARY KEY (id);


--
-- Name: hospital_access_agreements hospital_access_agreements_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY hospital_access_agreements
    ADD CONSTRAINT hospital_access_agreements_pkey PRIMARY KEY (id);


--
-- Name: hospitals hospitals_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY hospitals
    ADD CONSTRAINT hospitals_pkey PRIMARY KEY (id);


--
-- Name: idempotency_keys idempotency_keys_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY idempotency_keys
    ADD CONSTRAINT idempotency_keys_pkey PRIMARY KEY (id);


--
-- Name: incidents incidents_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY incidents
    ADD CONSTRAINT incidents_pkey PRIMARY KEY (id);


--
-- Name: ledger_accounts ledger_accounts_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY ledger_accounts
    ADD CONSTRAINT ledger_accounts_pkey PRIMARY KEY (id);


--
-- Name: ledger_entries ledger_entries_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY ledger_entries
    ADD CONSTRAINT ledger_entries_pkey PRIMARY KEY (id);


--
-- Name: login_logs login_logs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY login_logs
    ADD CONSTRAINT login_logs_pkey PRIMARY KEY (id);


--
-- Name: order_assignments order_assignments_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_assignments
    ADD CONSTRAINT order_assignments_pkey PRIMARY KEY (id);


--
-- Name: order_items order_items_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_items
    ADD CONSTRAINT order_items_pkey PRIMARY KEY (id);


--
-- Name: order_locations order_locations_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_locations
    ADD CONSTRAINT order_locations_pkey PRIMARY KEY (id);


--
-- Name: order_no_counters order_no_counters_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_no_counters
    ADD CONSTRAINT order_no_counters_pkey PRIMARY KEY (prefix);


--
-- Name: order_patient_snapshots order_patient_snapshots_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_patient_snapshots
    ADD CONSTRAINT order_patient_snapshots_pkey PRIMARY KEY (order_id);


--
-- Name: order_price_snapshots order_price_snapshots_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_price_snapshots
    ADD CONSTRAINT order_price_snapshots_pkey PRIMARY KEY (order_id);


--
-- Name: order_status_logs order_status_logs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY order_status_logs
    ADD CONSTRAINT order_status_logs_pkey PRIMARY KEY (id);


--
-- Name: orders orders_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY orders
    ADD CONSTRAINT orders_pkey PRIMARY KEY (id);


--
-- Name: outbox_events outbox_events_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY outbox_events
    ADD CONSTRAINT outbox_events_pkey PRIMARY KEY (id);


--
-- Name: partner_drivers partner_drivers_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY partner_drivers
    ADD CONSTRAINT partner_drivers_pkey PRIMARY KEY (id);


--
-- Name: partner_licenses partner_licenses_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY partner_licenses
    ADD CONSTRAINT partner_licenses_pkey PRIMARY KEY (id);


--
-- Name: partner_orgs partner_orgs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY partner_orgs
    ADD CONSTRAINT partner_orgs_pkey PRIMARY KEY (id);


--
-- Name: partner_vehicles partner_vehicles_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY partner_vehicles
    ADD CONSTRAINT partner_vehicles_pkey PRIMARY KEY (id);


--
-- Name: patient_invitations patient_invitations_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY patient_invitations
    ADD CONSTRAINT patient_invitations_pkey PRIMARY KEY (id);


--
-- Name: patient_relations patient_relations_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY patient_relations
    ADD CONSTRAINT patient_relations_pkey PRIMARY KEY (id);


--
-- Name: patient_sensitive patient_sensitive_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY patient_sensitive
    ADD CONSTRAINT patient_sensitive_pkey PRIMARY KEY (patient_id);


--
-- Name: patients patients_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY patients
    ADD CONSTRAINT patients_pkey PRIMARY KEY (id);


--
-- Name: payment_channel_configs payment_channel_configs_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY payment_channel_configs
    ADD CONSTRAINT payment_channel_configs_pkey PRIMARY KEY (id);


--
-- Name: payment_orders payment_orders_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY payment_orders
    ADD CONSTRAINT payment_orders_pkey PRIMARY KEY (id);


--
-- Name: payment_reconciliation payment_reconciliation_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY payment_reconciliation
    ADD CONSTRAINT payment_reconciliation_pkey PRIMARY KEY (id);


--
-- Name: payment_txns payment_txns_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY payment_txns
    ADD CONSTRAINT payment_txns_pkey PRIMARY KEY (id);


--
-- Name: platform_fee_settings platform_fee_settings_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY platform_fee_settings
    ADD CONSTRAINT platform_fee_settings_pkey PRIMARY KEY (id);


--
-- Name: price_book_items price_book_items_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY price_book_items
    ADD CONSTRAINT price_book_items_pkey PRIMARY KEY (id);


--
-- Name: price_books price_books_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY price_books
    ADD CONSTRAINT price_books_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY refresh_tokens
    ADD CONSTRAINT refresh_tokens_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_token_hash_key; Type: CONSTRAINT
--

ALTER TABLE ONLY refresh_tokens
    ADD CONSTRAINT refresh_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: refund_orders refund_orders_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY refund_orders
    ADD CONSTRAINT refund_orders_pkey PRIMARY KEY (id);


--
-- Name: service_records service_records_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY service_records
    ADD CONSTRAINT service_records_pkey PRIMARY KEY (id);


--
-- Name: service_skus service_skus_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY service_skus
    ADD CONSTRAINT service_skus_pkey PRIMARY KEY (id);


--
-- Name: settlement_batches settlement_batches_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY settlement_batches
    ADD CONSTRAINT settlement_batches_pkey PRIMARY KEY (id);


--
-- Name: settlement_items settlement_items_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY settlement_items
    ADD CONSTRAINT settlement_items_pkey PRIMARY KEY (id);


--
-- Name: staff_users staff_users_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY staff_users
    ADD CONSTRAINT staff_users_pkey PRIMARY KEY (id);


--
-- Name: surcharge_rules surcharge_rules_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY surcharge_rules
    ADD CONSTRAINT surcharge_rules_pkey PRIMARY KEY (id);


--
-- Name: system_actors system_actors_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY system_actors
    ADD CONSTRAINT system_actors_pkey PRIMARY KEY (code);


--
-- Name: users users_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: webhook_events webhook_events_pkey; Type: CONSTRAINT
--

ALTER TABLE ONLY webhook_events
    ADD CONSTRAINT webhook_events_pkey PRIMARY KEY (id);


--
-- Name: idx_audit_action_created; Type: INDEX
--

CREATE INDEX idx_audit_action_created ON audit_logs USING btree (action, created_at DESC);


--
-- Name: idx_audit_actor_created; Type: INDEX
--

CREATE INDEX idx_audit_actor_created ON audit_logs USING btree (actor_type, actor_id, created_at DESC);


--
-- Name: idx_audit_county_created; Type: INDEX
--

CREATE INDEX idx_audit_county_created ON audit_logs USING btree (county_id, created_at DESC);


--
-- Name: idx_audit_created; Type: INDEX
--

CREATE INDEX idx_audit_created ON audit_logs USING btree (created_at DESC, id DESC);


--
-- Name: idx_authorizations_patient; Type: INDEX
--

CREATE INDEX idx_authorizations_patient ON authorizations USING btree (patient_id);


--
-- Name: idx_caregiver_penalties_caregiver; Type: INDEX
--

CREATE INDEX idx_caregiver_penalties_caregiver ON caregiver_penalties USING btree (caregiver_id, created_at DESC);


--
-- Name: idx_caregiver_trainings_caregiver; Type: INDEX
--

CREATE INDEX idx_caregiver_trainings_caregiver ON caregiver_trainings USING btree (caregiver_id) WHERE (deleted_at = 0);


--
-- Name: idx_caregivers_county_status; Type: INDEX
--

CREATE INDEX idx_caregivers_county_status ON caregivers USING btree (county_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_consent_records_subject; Type: INDEX
--

CREATE INDEX idx_consent_records_subject ON consent_records USING btree (subject_id, signed_at DESC);


--
-- Name: idx_contract_instances_order; Type: INDEX
--

CREATE INDEX idx_contract_instances_order ON contract_instances USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: idx_contract_templates_code_status; Type: INDEX
--

CREATE INDEX idx_contract_templates_code_status ON contract_templates USING btree (code, status) WHERE (deleted_at = 0);


--
-- Name: idx_credentials_caregiver; Type: INDEX
--

CREATE INDEX idx_credentials_caregiver ON caregiver_credentials USING btree (caregiver_id) WHERE (deleted_at = 0);


--
-- Name: idx_credentials_expiring; Type: INDEX
--

CREATE INDEX idx_credentials_expiring ON caregiver_credentials USING btree (expires_at) WHERE (deleted_at = 0);


--
-- Name: idx_customers_county; Type: INDEX
--

CREATE INDEX idx_customers_county ON customers USING btree (county_id) WHERE (deleted_at = 0);


--
-- Name: idx_data_access_actor_created; Type: INDEX
--

CREATE INDEX idx_data_access_actor_created ON data_access_logs USING btree (actor_type, actor_id, created_at DESC);


--
-- Name: idx_earnings_caregiver; Type: INDEX
--

CREATE INDEX idx_earnings_caregiver ON caregiver_earnings USING btree (caregiver_id, completed_at DESC);


--
-- Name: idx_earnings_status_available; Type: INDEX
--

CREATE INDEX idx_earnings_status_available ON caregiver_earnings USING btree (status, available_at) WHERE (deleted_at = 0);


--
-- Name: idx_files_owner_created; Type: INDEX
--

CREATE INDEX idx_files_owner_created ON files USING btree (owner_actor_type, owner_id, created_at DESC, id) WHERE (deleted_at = 0);


--
-- Name: idx_files_pending_expires; Type: INDEX
--

CREATE INDEX idx_files_pending_expires ON files USING btree (expires_at) WHERE ((deleted_at = 0) AND ((status)::text = 'PENDING'::text));


--
-- Name: idx_hospital_access_hospital; Type: INDEX
--

CREATE INDEX idx_hospital_access_hospital ON hospital_access_agreements USING btree (hospital_id) WHERE (deleted_at = 0);


--
-- Name: idx_hospital_access_partner; Type: INDEX
--

CREATE INDEX idx_hospital_access_partner ON hospital_access_agreements USING btree (partner_org_id) WHERE (deleted_at = 0);


--
-- Name: idx_hospitals_county_status; Type: INDEX
--

CREATE INDEX idx_hospitals_county_status ON hospitals USING btree (county_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_idempotency_expires; Type: INDEX
--

CREATE INDEX idx_idempotency_expires ON idempotency_keys USING btree (expires_at);


--
-- Name: idx_incidents_order; Type: INDEX
--

CREATE INDEX idx_incidents_order ON incidents USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: idx_incidents_status; Type: INDEX
--

CREATE INDEX idx_incidents_status ON incidents USING btree (status, created_at DESC) WHERE (deleted_at = 0);


--
-- Name: idx_incidents_status_created; Type: INDEX
--

CREATE INDEX idx_incidents_status_created ON incidents USING btree (status, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_ledger_entries_biz; Type: INDEX
--

CREATE INDEX idx_ledger_entries_biz ON ledger_entries USING btree (biz_type, ref_id);


--
-- Name: idx_ledger_entries_order; Type: INDEX
--

CREATE INDEX idx_ledger_entries_order ON ledger_entries USING btree (order_id);


--
-- Name: idx_login_logs_subject_created; Type: INDEX
--

CREATE INDEX idx_login_logs_subject_created ON login_logs USING btree (subject_type, subject_id, created_at DESC);


--
-- Name: idx_order_assignments_caregiver; Type: INDEX
--

CREATE INDEX idx_order_assignments_caregiver ON order_assignments USING btree (caregiver_id, status, expires_at);


--
-- Name: idx_order_assignments_order; Type: INDEX
--

CREATE INDEX idx_order_assignments_order ON order_assignments USING btree (order_id, created_at DESC);


--
-- Name: idx_order_items_order; Type: INDEX
--

CREATE INDEX idx_order_items_order ON order_items USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: idx_order_locations_order_recorded; Type: INDEX
--

CREATE INDEX idx_order_locations_order_recorded ON order_locations USING btree (order_id, recorded_at DESC, id DESC);


--
-- Name: idx_order_locations_recorded_at; Type: INDEX
--

CREATE INDEX idx_order_locations_recorded_at ON order_locations USING btree (recorded_at);


--
-- Name: idx_order_status_logs_order; Type: INDEX
--

CREATE INDEX idx_order_status_logs_order ON order_status_logs USING btree (order_id, created_at, id);


--
-- Name: idx_orders_county_status_created; Type: INDEX
--

CREATE INDEX idx_orders_county_status_created ON orders USING btree (county_id, status, created_at DESC) WHERE (deleted_at = 0);


--
-- Name: idx_orders_customer_created; Type: INDEX
--

CREATE INDEX idx_orders_customer_created ON orders USING btree (customer_id, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_orders_customer_status_created; Type: INDEX
--

CREATE INDEX idx_orders_customer_status_created ON orders USING btree (customer_id, status, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_orders_hospital; Type: INDEX
--

CREATE INDEX idx_orders_hospital ON orders USING btree (hospital_id) WHERE (deleted_at = 0);


--
-- Name: idx_orders_status_created; Type: INDEX
--

CREATE INDEX idx_orders_status_created ON orders USING btree (status, created_at DESC) WHERE (deleted_at = 0);


--
-- Name: idx_outbox_aggregate; Type: INDEX
--

CREATE INDEX idx_outbox_aggregate ON outbox_events USING btree (aggregate_type, aggregate_id, created_at);


--
-- Name: idx_outbox_pending; Type: INDEX
--

CREATE INDEX idx_outbox_pending ON outbox_events USING btree (status, available_at, id);


--
-- Name: idx_partner_drivers_partner; Type: INDEX
--

CREATE INDEX idx_partner_drivers_partner ON partner_drivers USING btree (partner_org_id) WHERE (deleted_at = 0);


--
-- Name: idx_partner_licenses_expires; Type: INDEX
--

CREATE INDEX idx_partner_licenses_expires ON partner_licenses USING btree (expires_at) WHERE (deleted_at = 0);


--
-- Name: idx_partner_licenses_partner; Type: INDEX
--

CREATE INDEX idx_partner_licenses_partner ON partner_licenses USING btree (partner_org_id) WHERE (deleted_at = 0);


--
-- Name: idx_partner_orgs_county_type_status; Type: INDEX
--

CREATE INDEX idx_partner_orgs_county_type_status ON partner_orgs USING btree (county_id, type, status) WHERE (deleted_at = 0);


--
-- Name: idx_patient_invitations_patient; Type: INDEX
--

CREATE INDEX idx_patient_invitations_patient ON patient_invitations USING btree (patient_id, created_at DESC);


--
-- Name: idx_patient_relations_customer; Type: INDEX
--

CREATE INDEX idx_patient_relations_customer ON patient_relations USING btree (customer_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_patient_relations_patient; Type: INDEX
--

CREATE INDEX idx_patient_relations_patient ON patient_relations USING btree (patient_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_patients_customer; Type: INDEX
--

CREATE INDEX idx_patients_customer ON patients USING btree (customer_id) WHERE (deleted_at = 0);


--
-- Name: idx_patients_owner_created; Type: INDEX
--

CREATE INDEX idx_patients_owner_created ON patients USING btree (customer_id, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_payment_orders_order; Type: INDEX
--

CREATE INDEX idx_payment_orders_order ON payment_orders USING btree (order_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_payment_txns_payment_order; Type: INDEX
--

CREATE INDEX idx_payment_txns_payment_order ON payment_txns USING btree (payment_order_id);


--
-- Name: idx_price_books_county_status; Type: INDEX
--

CREATE INDEX idx_price_books_county_status ON price_books USING btree (county_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_refresh_tokens_expires; Type: INDEX
--

CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens USING btree (expires_at);


--
-- Name: idx_refresh_tokens_subject; Type: INDEX
--

CREATE INDEX idx_refresh_tokens_subject ON refresh_tokens USING btree (subject_type, subject_id);


--
-- Name: idx_refund_orders_order; Type: INDEX
--

CREATE INDEX idx_refund_orders_order ON refund_orders USING btree (order_id, status) WHERE (deleted_at = 0);


--
-- Name: idx_service_records_caregiver_created; Type: INDEX
--

CREATE INDEX idx_service_records_caregiver_created ON service_records USING btree (caregiver_id, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_settlement_batch_county; Type: INDEX
--

CREATE INDEX idx_settlement_batch_county ON settlement_batches USING btree (county_id, created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_staff_users_created; Type: INDEX
--

CREATE INDEX idx_staff_users_created ON staff_users USING btree (created_at DESC, id DESC) WHERE (deleted_at = 0);


--
-- Name: idx_surcharge_rules_book; Type: INDEX
--

CREATE INDEX idx_surcharge_rules_book ON surcharge_rules USING btree (price_book_id) WHERE (deleted_at = 0);


--
-- Name: uq_authorizations_order; Type: INDEX
--

CREATE UNIQUE INDEX uq_authorizations_order ON authorizations USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: uq_caregiver_accounts_caregiver; Type: INDEX
--

CREATE UNIQUE INDEX uq_caregiver_accounts_caregiver ON caregiver_accounts USING btree (caregiver_id) WHERE (deleted_at = 0);


--
-- Name: uq_caregiver_accounts_phone; Type: INDEX
--

CREATE UNIQUE INDEX uq_caregiver_accounts_phone ON caregiver_accounts USING btree (phone_hash) WHERE (deleted_at = 0);


--
-- Name: uq_caregiver_skills_caregiver_code; Type: INDEX
--

CREATE UNIQUE INDEX uq_caregiver_skills_caregiver_code ON caregiver_skills USING btree (caregiver_id, skill_code) WHERE (deleted_at = 0);


--
-- Name: uq_contract_instances_order_template; Type: INDEX
--

CREATE UNIQUE INDEX uq_contract_instances_order_template ON contract_instances USING btree (order_id, template_code, template_version) WHERE (deleted_at = 0);


--
-- Name: uq_contract_templates_code_version; Type: INDEX
--

CREATE UNIQUE INDEX uq_contract_templates_code_version ON contract_templates USING btree (code, version) WHERE (deleted_at = 0);


--
-- Name: uq_counties_code; Type: INDEX
--

CREATE UNIQUE INDEX uq_counties_code ON counties USING btree (code) WHERE (deleted_at = 0);


--
-- Name: uq_credentials_caregiver_file; Type: INDEX
--

CREATE UNIQUE INDEX uq_credentials_caregiver_file ON caregiver_credentials USING btree (caregiver_id, file_id) WHERE ((deleted_at = 0) AND (file_id IS NOT NULL));


--
-- Name: uq_earnings_order; Type: INDEX
--

CREATE UNIQUE INDEX uq_earnings_order ON caregiver_earnings USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: uq_files_object_key; Type: INDEX
--

CREATE UNIQUE INDEX uq_files_object_key ON files USING btree (object_key) WHERE (deleted_at = 0);


--
-- Name: uq_hospitals_county_name_active; Type: INDEX
--

CREATE UNIQUE INDEX uq_hospitals_county_name_active ON hospitals USING btree (county_id, name) WHERE (deleted_at = 0);


--
-- Name: uq_idempotency_actor_route_key; Type: INDEX
--

CREATE UNIQUE INDEX uq_idempotency_actor_route_key ON idempotency_keys USING btree (actor_type, actor_id, route, idem_key);


--
-- Name: uq_ledger_accounts_code; Type: INDEX
--

CREATE UNIQUE INDEX uq_ledger_accounts_code ON ledger_accounts USING btree (code) WHERE (deleted_at = 0);


--
-- Name: uq_order_assignments_active; Type: INDEX
--

CREATE UNIQUE INDEX uq_order_assignments_active ON order_assignments USING btree (order_id, caregiver_id) WHERE ((status)::text = ANY ((ARRAY['OFFERED'::character varying, 'ACCEPTED'::character varying])::text[]));


--
-- Name: uq_orders_order_no_active; Type: INDEX
--

CREATE UNIQUE INDEX uq_orders_order_no_active ON orders USING btree (order_no) WHERE (deleted_at = 0);


--
-- Name: uq_partner_orgs_county_type_name; Type: INDEX
--

CREATE UNIQUE INDEX uq_partner_orgs_county_type_name ON partner_orgs USING btree (county_id, type, name) WHERE (deleted_at = 0);


--
-- Name: uq_partner_vehicles_partner_plate; Type: INDEX
--

CREATE UNIQUE INDEX uq_partner_vehicles_partner_plate ON partner_vehicles USING btree (partner_org_id, plate_no) WHERE (deleted_at = 0);


--
-- Name: uq_patient_invitations_code; Type: INDEX
--

CREATE UNIQUE INDEX uq_patient_invitations_code ON patient_invitations USING btree (code_hash);


--
-- Name: uq_patient_invitations_pending; Type: INDEX
--

CREATE UNIQUE INDEX uq_patient_invitations_pending ON patient_invitations USING btree (patient_id) WHERE (((status)::text = 'PENDING'::text) AND (deleted_at = 0));


--
-- Name: uq_patient_relations_owner; Type: INDEX
--

CREATE UNIQUE INDEX uq_patient_relations_owner ON patient_relations USING btree (patient_id) WHERE (((role)::text = 'OWNER'::text) AND (deleted_at = 0));


--
-- Name: uq_patient_relations_patient_customer; Type: INDEX
--

CREATE UNIQUE INDEX uq_patient_relations_patient_customer ON patient_relations USING btree (patient_id, customer_id) WHERE (deleted_at = 0);


--
-- Name: uq_payment_channel_env; Type: INDEX
--

CREATE UNIQUE INDEX uq_payment_channel_env ON payment_channel_configs USING btree (channel, env) WHERE (deleted_at = 0);


--
-- Name: uq_payment_orders_out_trade_no; Type: INDEX
--

CREATE UNIQUE INDEX uq_payment_orders_out_trade_no ON payment_orders USING btree (out_trade_no);


--
-- Name: uq_payment_reconciliation_day; Type: INDEX
--

CREATE UNIQUE INDEX uq_payment_reconciliation_day ON payment_reconciliation USING btree (channel, env, bill_date);


--
-- Name: uq_payment_txns_transaction; Type: INDEX
--

CREATE UNIQUE INDEX uq_payment_txns_transaction ON payment_txns USING btree (transaction_id);


--
-- Name: uq_platform_fee_active; Type: INDEX
--

CREATE UNIQUE INDEX uq_platform_fee_active ON platform_fee_settings USING btree (active_key) WHERE (deleted_at = 0);


--
-- Name: uq_price_book_items_book_sku; Type: INDEX
--

CREATE UNIQUE INDEX uq_price_book_items_book_sku ON price_book_items USING btree (price_book_id, sku_code) WHERE (deleted_at = 0);


--
-- Name: uq_price_books_county_version; Type: INDEX
--

CREATE UNIQUE INDEX uq_price_books_county_version ON price_books USING btree (county_id, version) WHERE (deleted_at = 0);


--
-- Name: uq_refund_orders_refund_no; Type: INDEX
--

CREATE UNIQUE INDEX uq_refund_orders_refund_no ON refund_orders USING btree (refund_no);


--
-- Name: uq_service_records_order_active; Type: INDEX
--

CREATE UNIQUE INDEX uq_service_records_order_active ON service_records USING btree (order_id) WHERE (deleted_at = 0);


--
-- Name: uq_service_skus_code; Type: INDEX
--

CREATE UNIQUE INDEX uq_service_skus_code ON service_skus USING btree (code) WHERE (deleted_at = 0);


--
-- Name: uq_settlement_batch_no; Type: INDEX
--

CREATE UNIQUE INDEX uq_settlement_batch_no ON settlement_batches USING btree (batch_no) WHERE (deleted_at = 0);


--
-- Name: uq_settlement_item_batch_caregiver; Type: INDEX
--

CREATE UNIQUE INDEX uq_settlement_item_batch_caregiver ON settlement_items USING btree (batch_id, caregiver_id) WHERE (deleted_at = 0);


--
-- Name: uq_staff_users_email; Type: INDEX
--

CREATE UNIQUE INDEX uq_staff_users_email ON staff_users USING btree (email) WHERE ((deleted_at = 0) AND ((email)::text <> ''::text));


--
-- Name: uq_staff_users_phone; Type: INDEX
--

CREATE UNIQUE INDEX uq_staff_users_phone ON staff_users USING btree (phone_hash) WHERE (deleted_at = 0);


--
-- Name: uq_staff_users_username; Type: INDEX
--

CREATE UNIQUE INDEX uq_staff_users_username ON staff_users USING btree (username) WHERE (deleted_at = 0);


--
-- Name: uq_surcharge_rules_book_type; Type: INDEX
--

CREATE UNIQUE INDEX uq_surcharge_rules_book_type ON surcharge_rules USING btree (price_book_id, type) WHERE (deleted_at = 0);


--
-- Name: uq_users_email; Type: INDEX
--

CREATE UNIQUE INDEX uq_users_email ON users USING btree (email) WHERE ((deleted_at = 0) AND ((email)::text <> ''::text));


--
-- Name: uq_users_phone; Type: INDEX
--

CREATE UNIQUE INDEX uq_users_phone ON users USING btree (phone_hash) WHERE ((deleted_at = 0) AND (phone_hash <> ''::bpchar));


--
-- Name: uq_webhook_events_key; Type: INDEX
--

CREATE UNIQUE INDEX uq_webhook_events_key ON webhook_events USING btree (event_key);


--
-- Name: caregiver_credentials fk_caregiver_credentials_file; Type: FK CONSTRAINT
--

ALTER TABLE ONLY caregiver_credentials
    ADD CONSTRAINT fk_caregiver_credentials_file FOREIGN KEY (file_id) REFERENCES files(id);


--
-- PostgreSQL database dump complete
--


-- 账本科目（固定 id；图表种子，来自原 000014_settlement_ledger）
INSERT INTO ledger_accounts (id, code, name, type, created_at, updated_at, deleted_at) VALUES
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A1', 'PLATFORM_REVENUE', '平台服务收入', 'REVENUE', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A2', 'CAREGIVER_PAYABLE', '陪护员应付款', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A3', 'CUSTOMER_DEPOSIT', '客户预收/在途资金', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A4', 'PASS_THROUGH_PAYABLE', '代收代付款', 'LIABILITY', 0, 0, 0),
 ('01J9Z5X8K3M2N7P4Q6R8S0T0A5', 'BANK_SETTLEMENT', '银行结算存款', 'ASSET', 0, 0, 0)
ON CONFLICT (id) DO NOTHING;

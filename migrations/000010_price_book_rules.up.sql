-- guard-care 000010_price_book_rules (catalog console slice: surcharge rules per price book version)
-- Spec: docs/数据库设计.md §3.8.1.

CREATE TABLE surcharge_rules (
    id            CHAR(26)    PRIMARY KEY,
    price_book_id CHAR(26)    NOT NULL,
    type          VARCHAR(32) NOT NULL,
    value_bps     INT         NOT NULL DEFAULT 0,
    flat_cents    BIGINT      NOT NULL DEFAULT 0,
    config        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at    BIGINT      NOT NULL,
    updated_at    BIGINT      NOT NULL,
    deleted_at    BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT chk_surcharge_rules_type CHECK (type IN ('NIGHT_EMERGENCY','HOLIDAY','OVERTIME','CROSS_COUNTY'))
);
CREATE UNIQUE INDEX uq_surcharge_rules_book_type ON surcharge_rules(price_book_id, type) WHERE deleted_at = 0;
CREATE INDEX idx_surcharge_rules_book ON surcharge_rules(price_book_id) WHERE deleted_at = 0;

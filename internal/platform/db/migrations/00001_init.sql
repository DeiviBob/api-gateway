-- +goose Up
CREATE TABLE services (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name                  text        NOT NULL UNIQUE,
    version               text        NOT NULL DEFAULT '',
    upstream_url          text        NOT NULL,
    public_prefix         text,
    health_path           text        NOT NULL DEFAULT '/health',
    is_active             boolean     NOT NULL DEFAULT true,
    deactivated_by        text        CHECK (deactivated_by IN ('manual', 'health')),
    api_version           text        NOT NULL DEFAULT 'v1',
    cb_max_failures       int         NOT NULL DEFAULT 5   CHECK (cb_max_failures >= 0),
    cb_cooldown_seconds   int         NOT NULL DEFAULT 30  CHECK (cb_cooldown_seconds >= 0),
    health_fail_threshold int         NOT NULL DEFAULT 3   CHECK (health_fail_threshold >= 0),
    initial_weight        int         NOT NULL DEFAULT 100 CHECK (initial_weight BETWEEN 0 AND 100),
    registered_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE routes (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id      uuid        NOT NULL REFERENCES services (id) ON DELETE CASCADE,
    source          text        NOT NULL CHECK (source IN ('openapi', 'manual')),
    path_pattern    text        NOT NULL,
    upstream_url    text        NOT NULL,
    upstream_urls   text[]      NOT NULL CHECK (cardinality(upstream_urls) > 0),
    allowed_methods text[]      NOT NULL DEFAULT '{}',
    strip_prefix    boolean     NOT NULL DEFAULT true,
    auth_type       text        NOT NULL DEFAULT 'jwt',
    auth_scopes     text[]      NOT NULL DEFAULT '{}',
    rate_limit_rpm  int         NOT NULL DEFAULT 0   CHECK (rate_limit_rpm >= 0),
    timeout_ms      int         NOT NULL DEFAULT 5000,
    retry_count     int         NOT NULL DEFAULT 2   CHECK (retry_count >= 0),
    filters         jsonb       NOT NULL DEFAULT '[]',
    weight          int         NOT NULL DEFAULT 100 CHECK (weight BETWEEN 0 AND 100),
    pinned_fields   text[]      NOT NULL DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    -- Methods are stored normalized, so this index enforces the 409 of CA-18.3.
    UNIQUE (service_id, path_pattern, allowed_methods)
);
CREATE INDEX routes_service_id_idx ON routes (service_id);

CREATE TABLE api_keys (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key_hash       char(64)    NOT NULL UNIQUE,
    service_id     uuid        REFERENCES services (id) ON DELETE CASCADE,
    name           text        NOT NULL,
    scopes         text[]      NOT NULL DEFAULT '{}',
    rate_limit_rpm int         NOT NULL DEFAULT 0 CHECK (rate_limit_rpm >= 0),
    is_active      boolean     NOT NULL DEFAULT true,
    expires_at     timestamptz,
    rotated_from   uuid        REFERENCES api_keys (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_used_at   timestamptz
);
CREATE INDEX api_keys_created_at_idx ON api_keys (created_at DESC);

-- No FK on purpose: the log outlives the services it mentions (CA-23.5).
CREATE TABLE audit_log (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    at         timestamptz NOT NULL DEFAULT now(),
    actor      text        NOT NULL,
    action     text        NOT NULL,
    target     text        NOT NULL DEFAULT '',
    before     jsonb,
    after      jsonb,
    result     text        NOT NULL CHECK (result IN ('ok', 'denied', 'error')),
    request_id text        NOT NULL
);
CREATE INDEX audit_log_at_id_idx ON audit_log (at DESC, id DESC);
CREATE INDEX audit_log_target_idx ON audit_log (target);

CREATE TABLE config_state (
    id      smallint PRIMARY KEY CHECK (id = 1),
    version bigint   NOT NULL
);
INSERT INTO config_state (id, version) VALUES (1, 0);

-- +goose Down
DROP TABLE config_state;
DROP TABLE audit_log;
DROP TABLE api_keys;
DROP TABLE routes;
DROP TABLE services;

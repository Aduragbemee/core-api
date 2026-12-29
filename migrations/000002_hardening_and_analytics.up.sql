-- ============================================================================
-- Migration 000002: Production Hardening, Idempotency, Webhooks & Analytics
-- ============================================================================

-- 1. Webhook Event Deduplication (prevents replay / double-restock)
CREATE TABLE IF NOT EXISTS webhook_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider        TEXT NOT NULL,
    event_id        TEXT NOT NULL UNIQUE,
    event_type      TEXT NOT NULL,
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. API Idempotency Keys (prevents duplicate orders on retries)
CREATE TABLE IF NOT EXISTS idempotency_keys (
    key             TEXT PRIMARY KEY,
    request_path    TEXT NOT NULL,
    response_status INTEGER NOT NULL,
    response_body   JSONB NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_idempotency_keys_expires ON idempotency_keys (expires_at);

-- 3. Refresh Token Family Tracking (for reuse attack detection)
ALTER TABLE refresh_tokens
    ADD COLUMN IF NOT EXISTS family_id UUID NOT NULL DEFAULT gen_random_uuid();

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family_id ON refresh_tokens (family_id);

-- 4. Order Inventory Restored Flag (guarantees inventory is never restocked twice)
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS inventory_restored BOOLEAN NOT NULL DEFAULT FALSE;

-- 5. Analytics Events (streaming clicks, plays, page views, EPK downloads)
CREATE TABLE IF NOT EXISTS analytics_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type      TEXT NOT NULL CHECK (event_type IN ('release_view', 'track_play', 'stream_click', 'ticket_click', 'epk_download', 'merch_view')),
    resource_type   TEXT NOT NULL DEFAULT '',
    resource_id     TEXT NOT NULL DEFAULT '',
    platform        TEXT NOT NULL DEFAULT '',
    country         TEXT NOT NULL DEFAULT '',
    referrer        TEXT NOT NULL DEFAULT '',
    ip_hash         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_analytics_events_type_created ON analytics_events (event_type, created_at DESC);
CREATE INDEX idx_analytics_events_resource ON analytics_events (resource_type, resource_id);

-- 6. Full-text search indexes
CREATE INDEX IF NOT EXISTS idx_releases_title_lower ON releases (LOWER(title));
CREATE INDEX IF NOT EXISTS idx_events_title_city_lower ON events (LOWER(title), LOWER(city));
CREATE INDEX IF NOT EXISTS idx_products_title_lower ON products (LOWER(title));

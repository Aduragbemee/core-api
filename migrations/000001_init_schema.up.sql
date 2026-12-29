-- ============================================================================
-- AduragbemeeSings Core API - Initial PostgreSQL Schema
-- ============================================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Automatic updated_at trigger
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- 1. USERS & AUTHENTICATION (RBAC + Refresh Tokens)
-- ============================================================================

CREATE TABLE IF NOT EXISTS users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    full_name       TEXT NOT NULL,
    role            TEXT NOT NULL DEFAULT 'fan' CHECK (role IN ('admin', 'manager', 'editor', 'fan')),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_email ON users (LOWER(email));
CREATE INDEX idx_users_role ON users (role);

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id       UUID NOT NULL DEFAULT gen_random_uuid(),
    token_hash      TEXT NOT NULL UNIQUE,
    user_agent      TEXT NOT NULL DEFAULT '',
    ip_address      TEXT NOT NULL DEFAULT '',
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens (expires_at);

-- ============================================================================
-- 2. DISCOGRAPHY (Releases & Tracks)
-- ============================================================================

CREATE TABLE IF NOT EXISTS releases (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    release_type    TEXT NOT NULL CHECK (release_type IN ('single', 'ep', 'album', 'compilation', 'live')),
    release_date    DATE NOT NULL,
    cover_art_url   TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    record_label    TEXT NOT NULL DEFAULT '',
    upc             TEXT NOT NULL DEFAULT '',
    streaming_links JSONB NOT NULL DEFAULT '{}'::jsonb,
    credits         JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_featured     BOOLEAN NOT NULL DEFAULT FALSE,
    is_published    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_releases_slug ON releases (slug);
CREATE INDEX idx_releases_published_date ON releases (is_published, release_date DESC);
CREATE INDEX idx_releases_featured ON releases (is_featured) WHERE is_featured = TRUE;

CREATE TRIGGER trg_releases_updated_at
    BEFORE UPDATE ON releases
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS tracks (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    release_id        UUID NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
    track_number      INTEGER NOT NULL CHECK (track_number > 0),
    title             TEXT NOT NULL,
    duration_seconds  INTEGER NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
    isrc              TEXT NOT NULL DEFAULT '',
    explicit          BOOLEAN NOT NULL DEFAULT FALSE,
    preview_audio_url TEXT NOT NULL DEFAULT '',
    lyrics            TEXT NOT NULL DEFAULT '',
    featured_artists  TEXT[] NOT NULL DEFAULT '{}',
    streaming_links   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (release_id, track_number)
);

CREATE INDEX idx_tracks_release_id ON tracks (release_id, track_number ASC);

CREATE TRIGGER trg_tracks_updated_at
    BEFORE UPDATE ON tracks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 3. EVENTS & TOUR DATES
-- ============================================================================

CREATE TABLE IF NOT EXISTS events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    venue_name      TEXT NOT NULL,
    venue_address   TEXT NOT NULL DEFAULT '',
    city            TEXT NOT NULL,
    country         TEXT NOT NULL,
    event_date      TIMESTAMPTZ NOT NULL,
    doors_open_at   TIMESTAMPTZ,
    ticket_url      TEXT NOT NULL DEFAULT '',
    vip_ticket_url  TEXT NOT NULL DEFAULT '',
    poster_url      TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'upcoming' CHECK (status IN ('upcoming', 'sold_out', 'cancelled', 'postponed', 'completed')),
    is_featured     BOOLEAN NOT NULL DEFAULT FALSE,
    is_published    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_events_date ON events (event_date ASC);
CREATE INDEX idx_events_status_published ON events (status, is_published, event_date ASC);

CREATE TRIGGER trg_events_updated_at
    BEFORE UPDATE ON events
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 4. BOOKINGS & MANAGEMENT INQUIRIES
-- ============================================================================

CREATE TABLE IF NOT EXISTS bookings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference_code  TEXT NOT NULL UNIQUE,
    inquiry_type    TEXT NOT NULL CHECK (inquiry_type IN ('booking', 'press', 'collaboration', 'licensing', 'management', 'other')),
    full_name       TEXT NOT NULL,
    email           TEXT NOT NULL,
    phone           TEXT NOT NULL DEFAULT '',
    organization    TEXT NOT NULL DEFAULT '',
    event_date      DATE,
    event_location  TEXT NOT NULL DEFAULT '',
    budget_range    TEXT NOT NULL DEFAULT '',
    message         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'reviewing', 'negotiating', 'confirmed', 'declined', 'archived')),
    internal_notes  TEXT NOT NULL DEFAULT '',
    assigned_to     UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bookings_status ON bookings (status, created_at DESC);
CREATE INDEX idx_bookings_type ON bookings (inquiry_type);
CREATE INDEX idx_bookings_email ON bookings (LOWER(email));

CREATE TRIGGER trg_bookings_updated_at
    BEFORE UPDATE ON bookings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 5. FAN CLUB & NEWSLETTER (Subscribers & Announcements)
-- ============================================================================

CREATE TABLE IF NOT EXISTS subscribers (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email             TEXT NOT NULL UNIQUE,
    full_name         TEXT NOT NULL DEFAULT '',
    tier              TEXT NOT NULL DEFAULT 'free' CHECK (tier IN ('free', 'vip', 'inner_circle')),
    status            TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'unsubscribed', 'bounced')),
    source            TEXT NOT NULL DEFAULT 'website',
    country           TEXT NOT NULL DEFAULT '',
    tags              TEXT[] NOT NULL DEFAULT '{}',
    unsubscribe_token TEXT NOT NULL UNIQUE,
    subscribed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    unsubscribed_at   TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subscribers_status_tier ON subscribers (status, tier);
CREATE INDEX idx_subscribers_email ON subscribers (LOWER(email));

CREATE TRIGGER trg_subscribers_updated_at
    BEFORE UPDATE ON subscribers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS announcements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           TEXT NOT NULL,
    body            TEXT NOT NULL,
    audience_tier   TEXT NOT NULL DEFAULT 'all' CHECK (audience_tier IN ('all', 'free', 'vip', 'inner_circle')),
    is_exclusive    BOOLEAN NOT NULL DEFAULT FALSE,
    media_url       TEXT NOT NULL DEFAULT '',
    published_at    TIMESTAMPTZ,
    created_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_announcements_published ON announcements (published_at DESC NULLS LAST);

CREATE TRIGGER trg_announcements_updated_at
    BEFORE UPDATE ON announcements
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 6. MERCH STORE & ORDERS
-- ============================================================================

CREATE TABLE IF NOT EXISTS products (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    category        TEXT NOT NULL DEFAULT 'apparel' CHECK (category IN ('apparel', 'vinyl', 'cd', 'accessories', 'digital', 'bundle', 'other')),
    price_cents     BIGINT NOT NULL CHECK (price_cents >= 0),
    currency        TEXT NOT NULL DEFAULT 'USD',
    inventory_count INTEGER NOT NULL DEFAULT 0 CHECK (inventory_count >= 0),
    images          JSONB NOT NULL DEFAULT '[]'::jsonb,
    variants        JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_featured     BOOLEAN NOT NULL DEFAULT FALSE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_products_active_category ON products (is_active, category);
CREATE INDEX idx_products_slug ON products (slug);

CREATE TRIGGER trg_products_updated_at
    BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS orders (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number       TEXT NOT NULL UNIQUE,
    customer_email     TEXT NOT NULL,
    customer_name      TEXT NOT NULL,
    shipping_address   JSONB NOT NULL DEFAULT '{}'::jsonb,
    subtotal_cents     BIGINT NOT NULL CHECK (subtotal_cents >= 0),
    shipping_cents     BIGINT NOT NULL DEFAULT 0 CHECK (shipping_cents >= 0),
    total_cents        BIGINT NOT NULL CHECK (total_cents >= 0),
    currency           TEXT NOT NULL DEFAULT 'USD',
    payment_provider   TEXT NOT NULL DEFAULT 'stripe',
    payment_intent_id  TEXT NOT NULL DEFAULT '',
    tracking_number    TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'processing', 'shipped', 'delivered', 'cancelled', 'refunded')),
    inventory_restored BOOLEAN NOT NULL DEFAULT FALSE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_orders_status ON orders (status, created_at DESC);
CREATE INDEX idx_orders_customer_email ON orders (LOWER(customer_email));
CREATE INDEX idx_orders_payment_intent ON orders (payment_intent_id) WHERE payment_intent_id <> '';

CREATE TRIGGER trg_orders_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS order_items (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id         UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id       UUID REFERENCES products(id) ON DELETE SET NULL,
    product_title    TEXT NOT NULL,
    variant_label    TEXT NOT NULL DEFAULT '',
    quantity         INTEGER NOT NULL CHECK (quantity > 0),
    unit_price_cents BIGINT NOT NULL CHECK (unit_price_cents >= 0),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_order_items_order_id ON order_items (order_id);

-- ============================================================================
-- 7. EPK & MEDIA GALLERY (Artist Profile & Media Assets)
-- ============================================================================

CREATE TABLE IF NOT EXISTS artist_profile (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stage_name       TEXT NOT NULL,
    tagline          TEXT NOT NULL DEFAULT '',
    bio_short        TEXT NOT NULL DEFAULT '',
    bio_long         TEXT NOT NULL DEFAULT '',
    genres           TEXT[] NOT NULL DEFAULT '{}',
    location         TEXT NOT NULL DEFAULT '',
    booking_email    TEXT NOT NULL DEFAULT '',
    management_email TEXT NOT NULL DEFAULT '',
    press_email      TEXT NOT NULL DEFAULT '',
    hero_image_url   TEXT NOT NULL DEFAULT '',
    epk_pdf_url      TEXT NOT NULL DEFAULT '',
    social_links     JSONB NOT NULL DEFAULT '{}'::jsonb,
    press_quotes     JSONB NOT NULL DEFAULT '[]'::jsonb,
    achievements     JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_artist_profile_updated_at
    BEFORE UPDATE ON artist_profile
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS media_assets (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_type      TEXT NOT NULL CHECK (asset_type IN ('photo', 'video', 'press_clip', 'audio_preview', 'document')),
    title           TEXT NOT NULL,
    caption         TEXT NOT NULL DEFAULT '',
    url             TEXT NOT NULL,
    thumbnail_url   TEXT NOT NULL DEFAULT '',
    storage_key     TEXT NOT NULL DEFAULT '',
    mime_type       TEXT NOT NULL DEFAULT '',
    size_bytes      BIGINT NOT NULL DEFAULT 0,
    sort_order      INTEGER NOT NULL DEFAULT 0,
    is_featured     BOOLEAN NOT NULL DEFAULT FALSE,
    is_epk          BOOLEAN NOT NULL DEFAULT FALSE,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_media_assets_type ON media_assets (asset_type, sort_order ASC);
CREATE INDEX idx_media_assets_epk ON media_assets (is_epk) WHERE is_epk = TRUE;

CREATE TRIGGER trg_media_assets_updated_at
    BEFORE UPDATE ON media_assets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 8. AUDIT LOGS (Automated Admin Activity Tracking)
-- ============================================================================

CREATE TABLE IF NOT EXISTS audit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_email     TEXT NOT NULL DEFAULT '',
    action          TEXT NOT NULL,
    resource_type   TEXT NOT NULL,
    resource_id     TEXT NOT NULL DEFAULT '',
    ip_address      TEXT NOT NULL DEFAULT '',
    details         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC);
CREATE INDEX idx_audit_logs_resource ON audit_logs (resource_type, resource_id);

-- ============================================================================
-- 9. FAN PORTAL, VIP MEMBERSHIPS & TRANSACTIONAL EMAIL QUEUE
-- ============================================================================

CREATE TABLE IF NOT EXISTS fan_saved_releases (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    release_id  UUID NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, release_id)
);

CREATE INDEX idx_fan_saved_releases_user ON fan_saved_releases (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS fan_memberships (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                  UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    tier                     TEXT NOT NULL DEFAULT 'free' CHECK (tier IN ('free', 'vip', 'inner_circle')),
    status                   TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'past_due', 'cancelled', 'expired')),
    provider                 TEXT NOT NULL DEFAULT '',
    provider_subscription_id TEXT NOT NULL DEFAULT '',
    current_period_end       TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_fan_memberships_updated_at
    BEFORE UPDATE ON fan_memberships
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS email_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    to_email        TEXT NOT NULL,
    to_name         TEXT NOT NULL DEFAULT '',
    subject         TEXT NOT NULL,
    html_body       TEXT NOT NULL,
    template_type   TEXT NOT NULL DEFAULT 'generic',
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'sent', 'failed', 'dead_letter')),
    attempts        INTEGER NOT NULL DEFAULT 0,
    max_attempts    INTEGER NOT NULL DEFAULT 5,
    last_error      TEXT NOT NULL DEFAULT '',
    next_run_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_email_jobs_queue ON email_jobs (status, next_run_at ASC) WHERE status IN ('pending', 'failed');

CREATE TRIGGER trg_email_jobs_updated_at
    BEFORE UPDATE ON email_jobs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 10. IDEMPOTENCY, WEBHOOK DEDUPLICATION, ANALYTICS & SEARCH INDEXES
-- ============================================================================

CREATE TABLE IF NOT EXISTS webhook_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider        TEXT NOT NULL,
    event_id        TEXT NOT NULL UNIQUE,
    event_type      TEXT NOT NULL,
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    processed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key             TEXT PRIMARY KEY,
    request_path    TEXT NOT NULL,
    response_status INTEGER NOT NULL,
    response_body   JSONB NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_idempotency_keys_expires ON idempotency_keys (expires_at);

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

CREATE INDEX idx_releases_title_lower ON releases (LOWER(title));
CREATE INDEX idx_events_title_city_lower ON events (LOWER(title), LOWER(city));
CREATE INDEX idx_products_title_lower ON products (LOWER(title));

-- ============================================================================
-- SEED DEFAULT ARTIST PROFILE
-- ============================================================================

INSERT INTO artist_profile (
    stage_name,
    tagline,
    bio_short,
    genres,
    location,
    booking_email,
    management_email,
    press_email
) VALUES (
    'AduragbemeeSings',
    'Soulful, spirit-lifting soundscapes and contemporary Afro-gospel artistry.',
    'AduragbemeeSings is a vocalist, songwriter, and recording artist crafting timeless music.',
    ARRAY['Gospel', 'Afro-Soul', 'Contemporary'],
    'Lagos / London',
    'bookings@aduragbemeesings.com',
    'management@aduragbemeesings.com',
    'press@aduragbemeesings.com'
);

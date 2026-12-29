DROP INDEX IF EXISTS idx_products_title_lower;
DROP INDEX IF EXISTS idx_events_title_city_lower;
DROP INDEX IF EXISTS idx_releases_title_lower;
DROP TABLE IF EXISTS analytics_events;
ALTER TABLE orders DROP COLUMN IF EXISTS inventory_restored;
DROP INDEX IF EXISTS idx_refresh_tokens_family_id;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS family_id;
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS webhook_events;

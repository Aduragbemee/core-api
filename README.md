# AduragbemeeSings Core API

Production-grade Go backend and PostgreSQL architecture for the **AduragbemeeSings** musical artist brand.

## Stack & Architecture
- **Language & Router:** Go 1.26 + `chi/v5` (idiomatic, stdlib-compatible)
- **Database:** PostgreSQL 16 (`pgx/v5` connection pool + embedded SQL migrations)
- **Cache & Rate Limiting:** Redis 7 (`go-redis/v9`) with graceful fallback
- **Object Storage:** S3-compatible presigned uploads (AWS S3, Cloudflare R2, or MinIO)
- **Auth & Security:** JWT access tokens, rotating hashed refresh tokens, RBAC (`admin`, `manager`, `editor`, `fan`), bcrypt hashing, HMAC-SHA256 payment webhook verification, audit logging, and security headers
- **Docs:** Embedded OpenAPI 3.0.3 specification served with interactive Swagger UI at `/docs`

## Modules
1. **Discography** (`/api/v1/releases`, `/api/v1/admin/releases`) — Releases, tracks, lyrics, streaming links, Redis-cached public views
2. **Events & Tour Dates** (`/api/v1/events`, `/api/v1/admin/events`) — Upcoming shows, venues, ticket & VIP links
3. **Bookings & Management** (`/api/v1/bookings`, `/api/v1/admin/bookings`) — Public inquiry intake with reference codes + admin workflow
4. **Fan Club & Newsletter** (`/api/v1/fanclub/*`, `/api/v1/admin/fanclub/*`) — Subscriptions, token-based unsubscribe, tiered announcements
5. **Merch Store & Orders** (`/api/v1/merch/*`, `/api/v1/webhooks/payments`) — Catalog, transactional inventory-locking checkout, payment webhooks
6. **EPK & Media Gallery** (`/api/v1/epk/*`, `/api/v1/admin/epk/*`) — Artist profile, press quotes, S3 presigned media uploads

## Quick Start

```bash
cp .env.example .env
make docker-up
```

- API: `http://localhost:8080`
- Swagger UI: `http://localhost:8080/docs`
- Health / Readiness: `http://localhost:8080/healthz` & `http://localhost:8080/readyz`
- MinIO Console: `http://localhost:9001`

## Development Commands
```bash
make test     # Run unit tests with race detector
make vet      # Run go vet static analysis
make build    # Build cmd/api and cmd/migrate binaries
make migrate  # Run embedded SQL migrations standalone
```

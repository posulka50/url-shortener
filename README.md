# URL Shortener

URL shortening service with click analytics. Generates short codes (base62, 7 chars), redirects to original URLs, and tracks per-link click statistics. Redis caches hot links; PostgreSQL stores links and click history. Expired links return `410 Gone` and are cleaned up automatically by a background worker.

---

## Tech Stack

| Component | Technology |
|---|---|
| Language | Go 1.23 |
| HTTP Framework | Gin 1.9 |
| Cache | Redis 7 |
| Database | PostgreSQL 16 + pgx/v5 |
| Containerization | Docker (multi-stage Alpine build) |

---

## Architecture

```
POST /api/links → [Handler] → [Service] → PostgreSQL (persist)
                                        → Redis (cache with TTL)
                                        ← short_url in response

GET /:code      → [Handler] → [Service] → Redis hit  → 302 redirect
                                        → Redis miss → PostgreSQL
                                                     → expired? → 410 Gone
                                                     → found?   → warm cache → 302 redirect
                                        → goroutine → record click in PostgreSQL

Background worker (every 10 min): DELETE FROM links WHERE expires_at < NOW()
```

---

## Running

### Option A — Local (recommended for development)

Requires Go 1.23+ and Docker (for PostgreSQL and Redis).

```bash
# 1. Start infrastructure
docker-compose up postgres redis -d

# 2. Copy and configure environment
cp .env.example .env

# 3. Download dependencies
go mod tidy

# 4. Run the server
go run ./cmd/server
```

API: `http://localhost:8080`

---

### Option B — Full Docker Compose

```bash
cp .env.example .env

docker-compose up --build
```

All services (postgres, redis, app) start automatically. Database migrations are mounted as init SQL and applied on first PostgreSQL start.

---

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP server port |
| `DATABASE_URL` | `postgres://shortener:shortener@localhost:5432/shortener?sslmode=disable` | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `DEFAULT_TTL_HOURS` | `1` | Cache TTL for links without an expiry date |
| `BASE_URL` | `http://localhost:8080` | Base URL used in `short_url` responses |

---

## API Reference

### POST /api/links

Creates a short link.

**Request:**
```json
{
  "original_url": "https://example.com/very/long/path",
  "custom_code": "my-link",
  "expires_at": "2025-12-31T23:59:59Z"
}
```

`custom_code` and `expires_at` are optional. Omit `expires_at` for a permanent link.

**Response `201 Created`:**
```json
{
  "id": 1,
  "short_code": "my-link",
  "short_url": "http://localhost:8080/my-link",
  "original_url": "https://example.com/very/long/path",
  "expires_at": "2025-12-31T23:59:59Z",
  "created_at": "2024-01-15T10:00:00Z"
}
```

**curl:**
```bash
curl -X POST http://localhost:8080/api/links \
  -H "Content-Type: application/json" \
  -d '{"original_url": "https://example.com/very/long/path"}'
```

---

### GET /:code

Redirects to the original URL (`302 Found`).

Returns `404` if the code doesn't exist, `410 Gone` if the link has expired.

```bash
curl -L http://localhost:8080/my-link
```

---

### GET /api/links/:code/stats

Returns click analytics for a link.

```bash
curl http://localhost:8080/api/links/my-link/stats
```

**Response:**
```json
{
  "short_code": "my-link",
  "short_url": "http://localhost:8080/my-link",
  "original_url": "https://example.com/very/long/path",
  "total_clicks": 42,
  "last_clicked_at": "2024-01-15T11:30:00Z",
  "clicks_by_day": [
    { "date": "2024-01-15", "count": 30 },
    { "date": "2024-01-14", "count": 12 }
  ],
  "created_at": "2024-01-15T10:00:00Z"
}
```

---

### DELETE /api/links/:code

Deletes a link and invalidates its cache entry. Returns `204 No Content`.

```bash
curl -X DELETE http://localhost:8080/api/links/my-link
```

---

### GET /health

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

---

## Other Commands

```bash
# Build binary
go build -o bin/server ./cmd/server

# Run tests
go test ./...
```

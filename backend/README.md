# Gorvix Backend

Go + Echo v4, SQLite (pure Go, `modernc.org/sqlite`, no CGO).

## Run (dev)

Run from `backend/` so the default relative paths resolve to the sibling
`../data/` and `../images/` folders:

```sh
go run ./cmd/gorvix
```

## Config (env)

| Env | Default | Notes |
| --- | --- | --- |
| `GORVIX_ADDR` | `:8080` | Listen address |
| `GORVIX_DB` | `../data/gorvix.db` | SQLite path, relative to `backend/` |
| `GORVIX_ADMIN_EMAIL` | `admin@gorvix.local` | Seeded on first run (empty users table) |
| `GORVIX_ADMIN_PASSWORD` | `gorvix-admin` | Dev only, change in production |
| `GORVIX_IMAGES_DIR` | `../images` | Egg images dir, relative to `backend/` |

## Endpoints (tahap 1)

- `GET /api/health` → `{status, version}`
- `POST /api/auth/login` `{email, password}` → sets `gorvix_session` cookie (httpOnly, SameSite=Lax, 7 days), returns `{user}`
- `POST /api/auth/logout` → deletes session + cookie
- `GET /api/auth/me` → `{user}` (401 JSON without session)
- `GET /api/eggs` → `{eggs: [{name, path}]}` (auth required; egg = subfolder of images dir containing a `Dockerfile`)

CORS allows the dev frontend at `http://localhost:5173` with credentials.

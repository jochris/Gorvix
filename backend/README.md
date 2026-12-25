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
| `GORVIX_DATA_DIR` | `../data` | Data dir; server workdirs under `data/servers/<id>` |

## Endpoints (tahap 2)

- `GET /api/health` → `{status, version}`
- `POST /api/auth/login` `{email, password}` → sets `gorvix_session` cookie (httpOnly, SameSite=Lax, 7 days), returns `{user}`
- `POST /api/auth/logout` → deletes session + cookie
- `GET /api/auth/me` → `{user}` (401 JSON without session)
- `GET /api/eggs` → `{eggs: [{name, path, image, description, startup_command, env}]}` (auth; egg = subfolder of images dir containing a `Dockerfile`, optional `egg.json` overrides defaults)
- `GET /api/eggs/:name` → `{egg}`
- `GET /api/runtime` → `{docker_available, process_available}`
- `GET /api/servers` → `{servers: [...]}` (running servers include `usage`)
- `POST /api/servers` `{name, egg, runtime_mode, startup_command?, env?, memory_limit_mb?, cpu_limit_percent?, port?}` → 201 `{server}`; port auto-allocated from 20000 when omitted
- `GET /api/servers/:id` → `{server}` with live `usage` when running
- `DELETE /api/servers/:id` → stops, deletes row and workdir
- `POST /api/servers/:id/start|stop|restart` → `{server}`; docker mode without Docker returns 503 `Docker tidak tersedia di host ini`

Process mode runs the startup command via `sh -c` in the server workdir,
output appended to `.gorvix.log`, env includes `PORT`/`SERVER_PORT`.
RAM limit is enforced by a monitor that kills the process group when RSS
stays over the limit; CPU limit below 100% applies `nice`. Docker mode
runs `docker run` with `--memory`/`--cpus`, workdir mounted at
`/home/container`.

CORS allows the dev frontend at `http://localhost:5173` with credentials.

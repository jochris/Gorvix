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
| `GORVIX_DATA_DIR` | `../data` | Data dir; server workdirs under `data/servers/<id>`, backups under `data/backups/<id>` |

## Endpoints (tahap 6, backend 0.6.0)

- `GET /api/health` → `{status, version}`
- `POST /api/auth/login` `{email, password}` → sets `gorvix_session` cookie (httpOnly, SameSite=Lax, 7 days), returns `{user}`
- `POST /api/auth/logout` → deletes session + cookie
- `GET /api/auth/me` → `{user}` (session cookie or API key; 401 JSON without either). User JSON includes `role` (`admin`|`user`) and quota `max_servers`, `max_memory_mb`, `max_cpu_percent`; login email is trimmed + lowercased
- `PUT /api/auth/email` `{email, password}` → change own email (password must match, 403 if wrong; duplicate email 409; stored lowercase). Session only
- `PUT /api/auth/password` `{current_password, new_password}` → change own password (min 8; other sessions invalidated, current session stays). Session only
- `GET /api/auth/api-keys` (session only) → `{api_keys: [{id, name, prefix, created_at, last_used_at}]}`; `last_used_at` is null until first use
- `POST /api/auth/api-keys` (session only) `{name}` → 201 `{api_key: {...}, key: "gvx_..."}`; the full key is shown exactly once, only its SHA256 hash + display prefix are stored
- `DELETE /api/auth/api-keys/:id` (session only) → `{status: "ok"}`; a revoked key stops working immediately, another user's key id answers 404
- `GET /api/users` (admin only, session only, 403 for regular users and for API keys) → `{users: [...]}` each with `server_count`, `allocated_memory_mb`, `allocated_cpu_percent`
- `POST /api/users` (admin) `{email, password, role?, max_servers?, max_memory_mb?, max_cpu_percent?}` → 201 `{user}`; absent limits default to 3 servers / 1024 MB / 200% CPU for `user`, 0 (unlimited) for `admin`; duplicate email 409
- `PATCH /api/users/:id` (admin) `{role?, max_servers?, max_memory_mb?, max_cpu_percent?}` → partial update; demoting the last admin is 409
- `POST /api/users/:id/reset-password` (admin) `{password}` → sets password, invalidates all of that user's sessions
- `DELETE /api/users/:id` (admin) → 409 when the user still has servers, is the last admin, or is yourself
- `GET /api/eggs` → `{eggs: [{name, path, image, description, startup_command, env}]}` (auth; egg = subfolder of images dir containing a `Dockerfile`, optional `egg.json` overrides defaults)
- `GET /api/eggs/:name` → `{egg}`
- `GET /api/runtime` → `{docker_available, process_available}`
- `GET /api/servers` → `{servers: [...]}` (running servers include `usage`); admins see all servers, regular users only their own. Server JSON includes `user_id` and `owner_email`
- `POST /api/servers` `{name, egg, runtime_mode, startup_command?, env?, memory_limit_mb?, cpu_limit_percent?, port?, owner_id?}` → 201 `{server}`; port auto-allocated from 20000 when omitted. Checked against the owner's quota (server count, total RAM, total CPU): over quota is 403 naming the quota. Limit 0 means unlimited for admins and no allocation for regular users. Admins may pass `owner_id` to create for another user (unknown owner 400); regular users always own what they create
- `GET /api/servers/:id` → `{server}` with live `usage` when running. A server owned by someone else answers 404 `server tidak ditemukan`, same as a missing one — this applies to detail, delete, start/stop/restart, console, files, and limit edits
- `PATCH /api/servers/:id` `{memory_limit_mb?, cpu_limit_percent?}` → edit limits (owner or admin, values > 0), re-checked against the owner's quota excluding this server
- `DELETE /api/servers/:id` → stops, deletes row and workdir
- `POST /api/servers/:id/start|stop|restart` → `{server}`; docker mode without Docker returns 503 `Docker tidak tersedia di host ini`
- `GET /api/servers/:id/console` → WebSocket (session cookie auth, 401 before upgrade without it). Server sends `{"type":"status",...}`, then up to 200 backlog lines (`{"type":"line","stream":"log","backlog":true}` from `.gorvix.log`, or `docker logs --tail 200` in docker mode), then live lines (`stream`: `stdout`/`stderr`/`system`/`command`). Client sends `{"type":"command","text":"..."}`; the command is written to the server stdin and echoed to all viewers, or answered with `{"type":"error","message":...}` when the server is stopped or its stdin is unavailable (started before a backend restart). Many viewers per server are fine.
- `GET /api/servers/:id/files?path=` → list folder di workdir server (`.gorvix.log` disembunyikan)
- `POST /api/servers/:id/files` `{path, is_dir}` → buat file/folder baru, 409 kalau sudah ada
- `DELETE /api/servers/:id/files?path=` → hapus file/folder rekursif, root ditolak
- `GET /api/servers/:id/files/content?path=` → isi file teks, maks 1 MB, binary ditolak 400
- `PUT /api/servers/:id/files/content` `{path, content}` → simpan editor, atomik
- `POST /api/servers/:id/files/rename` `{from, to}` → rename/pindah, tujuan tidak boleh sudah ada
- `POST /api/servers/:id/files/upload?path=` → multipart `file`, streaming, maks 100 MB per file, menimpa nama yang sama
- `GET /api/servers/:id/files/download?path=` → download file
- Semua path file divalidasi: `../`, path absolut, dan symlink keluar workdir ditolak; `.gorvix.log` tidak bisa dibaca/diedit/dihapus dari file manager (403)
- `POST /api/servers/:id/console/command` `{command}` → `{status: "ok"}`; HTTP version of typing in the console (session or API key), echoed to live viewers; stopped server 409
- `GET /api/servers/:id/backups` → `{backups: [{name, size, created_at}]}` newest first
- `POST /api/servers/:id/backups` `{name?}` → 201 `{backup: {...}}`; tar.gz of the whole workdir except `.gorvix.log` (symlinks and special files are skipped), stored in `data/backups/<server-id>/`, default name is a timestamp, max 10 per server (409 past that), duplicate name 409, unsafe name 400
- `GET /api/servers/:id/backups/:name/download` → the `.tar.gz` file
- `POST /api/servers/:id/backups/:name/restore` → `{status: "ok"}`; server must be stopped (409 while running). Every archive entry is validated before anything changes — absolute paths, `..` traversal, symlinks/hardlinks, and device/fifo entries are rejected with 400 and the workdir stays untouched — then the archive is extracted to a temp folder and swapped in, preserving the current `.gorvix.log`
- `DELETE /api/servers/:id/backups/:name` → `{status: "ok"}`; deleting a server also deletes its backup folder
- `GET /api/servers/:id/schedules` → `{schedules: [{id, server_id, name, cron, action, command, enabled, last_run_at, last_status, created_at}]}`; `last_run_at` is null and `last_status` empty until the first run, then `"ok"` or `"error: ..."`
- `POST /api/servers/:id/schedules` `{name, cron, action, command, enabled}` → 201 `{schedule: {...}}`; actions: `restart`, `start`, `stop`, `backup`, `command` (command required for the `command` action, cleared for the others); `enabled` defaults to true
- `PATCH /api/servers/:id/schedules/:sid` (same fields, all optional) → `{schedule: {...}}`, validated on the merged result
- `DELETE /api/servers/:id/schedules/:sid` → `{status: "ok"}`

Backup and schedule endpoints follow the same ownership rule as the
rest: another user's server answers 404.

### API key auth

Besides the session cookie, `requireAuth` endpoints accept
`Authorization: Bearer gvx_...`. The caller acts as the key's owner, so
ownership (other users' servers answer 404) and quota checks apply
exactly as with a session, and `last_used_at` is stamped on use.
Sensitive endpoints stay session-only and answer a valid key with 403:
`/api/auth/email`, `/api/auth/password`, all of `/api/auth/api-keys`,
and `/api/users*` (admin user management, even for an admin's key).
`GET /api/auth/me` accepts a key. Deleting a user deletes their keys.

```sh
# Buat API key (butuh session login; key utuh cuma tampil sekali):
curl -b cookies.txt -X POST localhost:8080/api/auth/api-keys \
  -H 'Content-Type: application/json' -d '{"name":"ci-deploy"}'
# → {"api_key":{"id":1,"name":"ci-deploy","prefix":"gvx_AbCd1234",...},"key":"gvx_..."}

# Pakai key-nya:
curl localhost:8080/api/servers -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/restart -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/console/command \
  -H 'Authorization: Bearer gvx_...' -H 'Content-Type: application/json' \
  -d '{"command":"say halo"}'
```

### Schedules

Cron is 5 fields (`menit jam tanggal bulan hari`, host timezone) with
`*`, `*/n`, numbers, `a-b` ranges, and comma lists; day-of-week takes
0-7 (0 and 7 are Sunday), and when both day-of-month and day-of-week
are restricted a day matches when either does, like classic cron. The
scheduler wakes at the top of every minute, runs due enabled schedules
once per minute, and records `last_run_at`/`last_status`. Minutes
missed while the backend was down are not caught up. A `command`
schedule on a stopped server records an error instead of queueing.

Older databases migrate in place on open: missing quota/`user_id` columns
are added (checked via `PRAGMA table_info`), the tahap 6 `schedules` and
`api_keys` tables are created if absent, and legacy ownerless servers
are assigned to the first admin (smallest id), or the first user when
there is no admin.

Process mode runs the startup command via `sh -c` in the server workdir,
output captured line by line into `.gorvix.log` and the live console,
stdin pipe kept for console commands, env includes `PORT`/`SERVER_PORT`.
RAM limit is enforced by a monitor that kills the process group when RSS
stays over the limit; CPU limit below 100% applies `nice`. Docker mode
runs `docker run -i` with `--memory`/`--cpus`, workdir mounted at
`/home/container`; console logs come from `docker logs -f` and commands
go through a `docker attach` session.

CORS allows the dev frontend at `http://localhost:5173` with credentials.

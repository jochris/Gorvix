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

## Endpoints (tahap 5, backend 0.5.0)

- `GET /api/health` → `{status, version}`
- `POST /api/auth/login` `{email, password}` → sets `gorvix_session` cookie (httpOnly, SameSite=Lax, 7 days), returns `{user}`
- `POST /api/auth/logout` → deletes session + cookie
- `GET /api/auth/me` → `{user}` (401 JSON without session). User JSON includes `role` (`admin`|`user`) and quota `max_servers`, `max_memory_mb`, `max_cpu_percent`; login email is trimmed + lowercased
- `PUT /api/auth/email` `{email, password}` → change own email (password must match, 403 if wrong; duplicate email 409; stored lowercase)
- `PUT /api/auth/password` `{current_password, new_password}` → change own password (min 8; other sessions invalidated, current session stays)
- `GET /api/users` (admin only, 403 for regular users) → `{users: [...]}` each with `server_count`, `allocated_memory_mb`, `allocated_cpu_percent`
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

Older databases migrate in place on open: missing quota/`user_id` columns
are added (checked via `PRAGMA table_info`) and legacy ownerless servers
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

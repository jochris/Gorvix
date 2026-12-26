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
| `GORVIX_IMAGES_DIR` | `images` next to the binary, else `../images` | Egg images dir |
| `GORVIX_DATA_DIR` | `../data` | Data dir; server workdirs under `data/servers/<id>`, backups under `data/backups/<id>`, databases under `data/databases/<id>` |

## Endpoints

Everything outside `/api` serves the embedded frontend build
(`internal/webui`, `go:embed`): static files from `web/dist` copied in
at build time (`make build` in the repo root, or the release
workflow), SPA fallback to `index.html`, hashed `assets/` cached
forever, `index.html` and API responses sent with `no-store`. Unknown `/api/*` paths stay JSON
404s and a missing `assets/` file is a plain 404. The repo only
carries a placeholder `index.html` under `internal/webui/dist/` so
`go build` works without a frontend build; the rest of that folder is
gitignored. One binary, one port.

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
- `GET /api/eggs` → `{eggs: [{name, path, image, description, startup_command, env, source, custom}]}` (auth; builtin eggs are subfolders of the images dir containing a `Dockerfile`, optional `egg.json` overrides defaults; custom eggs are admin-imported rows with `source: "custom"`, `custom: true`, empty `path`. Merged and sorted by name)
- `GET /api/eggs/:name` → `{egg}` (builtin or custom)
- `POST /api/eggs/import` (admin, session only) → 201 `{egg}`; body is raw egg JSON in Gorvix format `{name, description?, image?, startup|startup_command, env?}` or Pterodactyl format `{name, description?, docker_images: {label: image} | docker_image, startup, variables: [{env_variable, default_value}]}`. Pterodactyl mapping: image picked deterministically by sorted `docker_images` label, env from `variables` defaults, `{{VAR}}` in startup becomes `${VAR}`. Name is trimmed + lowercased and must be a slug (`^[a-z0-9][a-z0-9_-]{1,63}$`), startup is required, env keys must be valid identifiers, violations are 400 with the reason; a name colliding with a builtin or custom egg is 409. The import format (`gorvix`|`pterodactyl`) is stored with the egg. Custom eggs work everywhere builtin ones do (create server, docker image)
- `GET /api/eggs/:name/export` (admin, session only) → downloads `<name>.json` in Gorvix format (`{name, description, image, startup_command, env}`), re-importable as-is; unknown egg 404
- `DELETE /api/eggs/:name` (admin, session only) → `{status: "ok"}` for custom eggs; builtin eggs are 403, unknown names 404
- `GET /api/runtime` → `{docker_available, process_available}`
- `GET /api/servers` → `{servers: [...]}` (running servers include `usage`); admins see all servers, regular users their own plus servers they are a subuser of. Server JSON includes `user_id`, `owner_email`, `access_role` (`admin`|`owner`|`subuser`) and `permissions` (the caller's permission set on that server; all of them for admin/owner)
- `POST /api/servers` `{name, egg, runtime_mode, startup_command?, env?, memory_limit_mb?, cpu_limit_percent?, port?, owner_id?}` → 201 `{server}`; port auto-allocated from 20000 when omitted. Checked against the owner's quota (server count, total RAM, total CPU): over quota is 403 naming the quota. Limit 0 means unlimited for admins and no allocation for regular users. Admins may pass `owner_id` to create for another user (unknown owner 400); regular users always own what they create
- `GET /api/servers/:id` → `{server}` with live `usage` when running; any caller with access (admin, owner, subuser) may read it. A caller with no relationship to the server answers 404 `server tidak ditemukan`, same as a missing one, this applies to every per-server endpoint
- `PATCH /api/servers/:id` `{name?, startup_command?, memory_limit_mb?, cpu_limit_percent?}` → edit settings and limits (owner or admin only; a subuser gets 403, values > 0), re-checked against the owner's quota excluding this server
- `DELETE /api/servers/:id` → stops, deletes row, workdir, backup folder, and databases folder (owner or admin only; subuser 403)
- `POST /api/servers/:id/start|stop|restart` → `{server}`; docker mode without Docker returns 503 `Docker tidak tersedia di host ini`
- `GET /api/servers/:id/console` → WebSocket (session cookie auth, 401 before upgrade without it). Server sends `{"type":"status",...}`, then up to 200 backlog lines (`{"type":"line","stream":"log","backlog":true}` from `.gorvix.log`, or `docker logs --tail 200` in docker mode), then live lines (`stream`: `stdout`/`stderr`/`system`/`command`). Opening it needs the `console.view` permission; `can_command` in the status message is false without `console.command`, and command messages from such a viewer are answered with a permission error. Client sends `{"type":"command","text":"..."}`; the command is written to the server stdin and echoed to all viewers, or answered with `{"type":"error","message":...}` when the server is stopped or its stdin is unavailable (started before a backend restart). Many viewers per server are fine.
- `GET /api/servers/:id/files?path=` → list folder di workdir server (`.gorvix.log` disembunyikan)
- `POST /api/servers/:id/files` `{path, is_dir}` → buat file/folder baru, 409 kalau sudah ada
- `DELETE /api/servers/:id/files?path=` → hapus file/folder rekursif, root ditolak
- `GET /api/servers/:id/files/content?path=` → isi file teks, maks 1 MB, binary ditolak 400
- `PUT /api/servers/:id/files/content` `{path, content}` → simpan editor, atomik
- `POST /api/servers/:id/files/rename` `{from, to}` → rename/pindah, tujuan tidak boleh sudah ada
- `POST /api/servers/:id/files/upload?path=` → multipart `file`, streaming, maks 100 MB per file, menimpa nama yang sama
- `GET /api/servers/:id/files/download?path=` → download file
- `POST /api/servers/:id/files/extract` `{path, destination?}` → extract `.zip`/`.tar.gz`/`.tgz` ke folder arsipnya (atau `destination` yang sudah ada); semua entri divalidasi dulu, traversal/absolut/symlink/hardlink/device ditolak 400, maks 1 GiB hasil extract dan 10000 entri, entri `.gorvix.log` di root dilewati, butuh `files.write`
- `POST /api/servers/:id/files/compress` `{path}` → compress file/folder jadi `<nama>.zip` di folder yang sama (nama bentrok jadi `<nama> (1).zip`, tidak pernah menimpa), symlink/file khusus dilewati, maks 1 GiB isi, butuh `files.write`
- Semua path file divalidasi: `../`, path absolut, dan symlink keluar workdir ditolak; `.gorvix.log` tidak bisa dibaca/diedit/dihapus dari file manager (403)
- `POST /api/servers/:id/console/command` `{command}` → `{status: "ok"}`; HTTP version of typing in the console (session or API key, needs `console.command`), echoed to live viewers; stopped server 409
- `GET /api/servers/:id/backups` → `{backups: [{name, size, created_at}]}` newest first
- `POST /api/servers/:id/backups` `{name?}` → 201 `{backup: {...}}`; tar.gz of the whole workdir except `.gorvix.log` (symlinks and special files are skipped), stored in `data/backups/<server-id>/`, default name is a timestamp, max 10 per server (409 past that), duplicate name 409, unsafe name 400
- `GET /api/servers/:id/backups/:name/download` → the `.tar.gz` file
- `POST /api/servers/:id/backups/:name/restore` → `{status: "ok"}`; server must be stopped (409 while running). Every archive entry is validated before anything changes: absolute paths, `..` traversal, symlinks/hardlinks, and device/fifo entries are rejected with 400 and the workdir stays untouched, then the archive is extracted to a temp folder and swapped in, preserving the current `.gorvix.log`
- `DELETE /api/servers/:id/backups/:name` → `{status: "ok"}`; deleting a server also deletes its backup folder
- `GET /api/servers/:id/schedules` → `{schedules: [{id, server_id, name, cron, action, command, enabled, last_run_at, last_status, created_at}]}`; `last_run_at` is null and `last_status` empty until the first run, then `"ok"` or `"error: ..."`
- `POST /api/servers/:id/schedules` `{name, cron, action, command, enabled}` → 201 `{schedule: {...}}`; actions: `restart`, `start`, `stop`, `backup`, `command` (command required for the `command` action, cleared for the others); `enabled` defaults to true
- `PATCH /api/servers/:id/schedules/:sid` (same fields, all optional) → `{schedule: {...}}`, validated on the merged result
- `DELETE /api/servers/:id/schedules/:sid` → `{status: "ok"}`

Backup and schedule endpoints need the `backup` / `schedule`
permission respectively (see Subusers below); a stranger's server
still answers 404.

- `GET /api/servers/:id/subusers` → `{subusers: [{user_id, email, permissions, created_at}], my_permissions: [...], can_manage: bool}`; owner/admin see every subuser, a subuser sees only their own row
- `POST /api/servers/:id/subusers` (owner/admin) `{email, permissions}` → 201 `{subuser}`; the email must belong to a registered user (400 otherwise), the owner cannot be a subuser (400), a duplicate is 409, an unknown permission string is 400 naming it. Permissions are deduplicated and stored in canonical order
- `PATCH /api/servers/:id/subusers/:userId` (owner/admin) `{permissions}` → `{subuser}`; unknown subuser 404
- `DELETE /api/servers/:id/subusers/:userId` (owner/admin) → `{status: "ok"}`; unknown subuser 404. Access ends immediately
- `GET /api/servers/:id/databases` → `{databases: [{id, name, filename, path, size, created_at}]}`; these are honest local SQLite files, `path` is `data/databases/<server-id>/<name>.db`
- `POST /api/servers/:id/databases` `{name}` → 201 `{database}`; creates a valid empty SQLite file at `data/databases/<server-id>/<name>.db`. Name must match `^[A-Za-z0-9_-]{1,64}$` (400), duplicate name or a sixth database (max 5 per server) is 409
- `GET /api/servers/:id/databases/:dbId/download` → the `.db` file as an attachment; unknown id 404
- `DELETE /api/servers/:id/databases/:dbId` → `{status: "ok"}`, deletes row and file; unknown id 404
- `POST /api/servers/:id/clone` `{name?}` → 201 `{server}`; owner/admin only (subuser 403, stranger 404). Copies egg, runtime mode, startup command, env, and limits, plus the workdir contents except the root `.gorvix.log` (symlinks and special files are skipped, never followed). The clone keeps the original owner (even when an admin clones), counts against the owner's quota exactly like a create (403 over quota), gets a fresh auto-allocated port, starts `stopped`, and defaults to the name `"<name> salinan"`. Subusers, backups, schedules, and databases are not copied
- `GET /api/activity?limit=` → `{activity: [{id, user_id, email, action, detail, created_at}]}` newest first; admins see everyone's rows, regular users only their own. `limit` defaults to 100, caps at 200, and an invalid/non-positive value falls back to the default. Recorded actions: `auth.login`, `server.create|delete|start|stop|restart|clone`, `backup.create|restore`, `user.create|update|delete`, `user.password.reset`, `subuser.add|remove`, `api.key.create|revoke`. Email is a snapshot (history survives account deletion), detail never contains passwords or API keys, and the table is pruned to the newest 1000 rows on insert. Schedule-triggered power/backup runs have no acting user and are not recorded

### Subusers and permissions

An owner (or admin) can grant another registered user access to one
server with a per-feature permission set: `console.view`,
`console.command`, `power.start`, `power.stop`, `power.restart`,
`files.read` (list/read/download), `files.write`
(write/create/rename/delete/upload), `backup` (all backup
endpoints), `schedule` (all schedule endpoints), and `database`
(all database endpoints). `POST .../start|stop|restart` each need
their own `power.*` permission. Admins and the owner implicitly hold
every permission. A subuser missing the permission an endpoint needs
gets 403 (`kamu tidak punya izin <permission> untuk server ini`), karena
they already know the server exists, while a caller with no
relationship to the server keeps getting the hiding 404. Editing
limits, deleting the server, and managing subusers stay owner/admin
only (subuser 403). Subuser grants are removed when the server or
the user is deleted. API keys act as their owner, so a subuser's key
carries exactly their granted permissions.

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
`api_keys` tables, the tahap 7 `subusers`, `server_databases`, and
`custom_eggs` tables, and the tahap 8 `activity` table are created if
absent, and legacy ownerless servers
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

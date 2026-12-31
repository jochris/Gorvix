<p align="center">
  <a href="README.md">English</a> | <a href="README.id.md">Bahasa Indonesia</a>
</p>

<p align="center">
  <img src="web/public/logo-g.svg" alt="Gorvix" width="96" />
</p>

<h1 align="center">Gorvix</h1>

<p align="center">
  A lightweight and flexible server management panel for bots, apps,
  websites, and game servers. Runs on any Linux server, big or small.
</p>

<p align="center">
  <img alt="Version" src="https://img.shields.io/badge/version-0.11.0-2ea44f" />
  <img alt="Backend" src="https://img.shields.io/badge/backend-Go-00ADD8?logo=go&logoColor=white" />
  <img alt="Frontend" src="https://img.shields.io/badge/frontend-React-61DAFB?logo=react&logoColor=black" />
  <img alt="Platform" src="https://img.shields.io/badge/platform-Linux%20amd64%20%7C%20arm64%20%7C%20armv7-FCC624?logo=linux&logoColor=black" />
</p>

Gorvix is a single application server panel, with no separate daemon.
The frontend is embedded into the backend binary, so the panel runs
from one file on one port. The concept is similar to server panels in
general, but built simpler and able to run on small servers.

## Screenshots

<table align="center">
  <tr>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/dashboard.png" alt="Gorvix dashboard" width="280" />
      <br />
      <strong>Dashboard</strong>
    </td>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/console.png" alt="Gorvix console with CPU and RAM charts" width="280" />
      <br />
      <strong>Console and usage charts</strong>
    </td>
  </tr>
  <tr>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/editor.png" alt="Gorvix file editor with syntax highlighting" width="280" />
      <br />
      <strong>File editor</strong>
    </td>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/settings.png" alt="Gorvix server settings" width="280" />
      <br />
      <strong>Server settings</strong>
    </td>
  </tr>
</table>

## Features

### Servers

- Users create their own servers from any egg within their quota, admins can create for any owner
- Real-time console, live logs, and sending commands to the server
- CPU and RAM usage charts, uptime ticking every second
- Edit the name, startup command, RAM limit, and CPU limit
- Clone your own server together with its folder contents
- Indonesian and English languages

### Files

- Server panel style file manager: upload, download, edit, rename, delete
- Extract zip and tar.gz, compress files or folders into a zip
- Select many files at once to move, compress, or delete
- Move files using a relative path such as `../`

### Users

- Admin and user roles, every server has an owner
- Per user quotas: server count, total RAM, and total CPU
- Per server subusers with per feature permissions
- Activity log to see who did what

### Automation

- Per server tar.gz backups, with download and restore
- Cron schedules for restart, start, stop, backup, or commands
- API keys for API access from scripts and CI
- A local SQLite database per server

## Built-in eggs

| Egg | Use | Default startup |
| --- | --- | --- |
| `base` | Plain Ubuntu, for anything | `bash main.sh` |
| `nodejs` | Node.js apps and bots | `node index.js` |
| `whatsapp-bot` | WhatsApp and Telegram bots, ffmpeg ready | `npm start` |
| `bun` | Fast JS and TS runtime | `bun run index.ts` |
| `python` | Python apps and bots | `python3 main.py` |
| `go` | Go apps | `go run .` |
| `java` | Java apps | `java -jar server.jar` |
| `static-web` | Static websites | `python3 -m http.server` |
| `minecraft` | Minecraft Java server | `java -jar server.jar nogui` |

Admins can also import custom eggs in Gorvix or Pterodactyl format,
export them back to JSON, and delete custom eggs.

## Install

One command on any Linux amd64 or arm64 server:

```sh
curl -fsSL https://raw.githubusercontent.com/jochris/Gorvix/main/install.sh | sh
```

The installer will:

1. Download the latest release binary from GitHub and verify its checksum.
2. Prepare the install folder, data, and built-in eggs.
3. Create a random admin password shown once, keep it safe.
4. Run the panel as a systemd service when available, or with
   nohup where systemd is not available, such as containers or
   Android through Termux or proot.

The panel opens at `http://localhost:8080`. Run the same command to
upgrade, existing data and passwords are not overwritten.

Installer settings through env: `GORVIX_INSTALL_DIR`, `GORVIX_VERSION`,
`GORVIX_ADDR`, `GORVIX_ADMIN_EMAIL`, and `GORVIX_ADMIN_PASSWORD`.

## Run manually

Build from source, requires Go and Node.js:

```sh
git clone https://github.com/jochris/Gorvix.git
cd Gorvix
make build
./gorvix
```

Development mode, backend and frontend separate:

```sh
cd backend && go run ./cmd/gorvix
cd web && npm install && npm run dev
```

The backend runs on port 8080, the frontend dev server on port 5173
and proxies `/api` to the backend.

## Configuration

| Env | Default | Description |
| --- | --- | --- |
| `GORVIX_ADDR` | `:8080` | Panel listen address |
| `GORVIX_DB` | `../data/gorvix.db` | SQLite database file |
| `GORVIX_DATA_DIR` | `../data` | Server, backup, and database data folder |
| `GORVIX_IMAGES_DIR` | `images` next to the binary | Built-in eggs folder |
| `GORVIX_ADMIN_EMAIL` | `admin@gorvix.local` | First admin email |
| `GORVIX_ADMIN_PASSWORD` | `gorvix-admin` | First admin password |

The first admin is created automatically while the database is still
empty. The default password is only for local development, change it
before using the panel for real, especially once it is online through
a domain.

## Project structure

```text
gorvix/
├── backend/     Go, Echo, SQLite, embedded frontend
├── web/         React, Vite, TypeScript, Tailwind
├── images/      Built-in eggs
├── install.sh   One command installer
├── Makefile     Frontend and binary build
└── data/        Local data, not in git
```

## API

Create an API key from Settings in the panel. The full key is shown
only once, only its hash is stored on the server. Use the key through
the `Authorization: Bearer` header:

```sh
curl localhost:8080/api/servers -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/restart -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/backups -H 'Authorization: Bearer gvx_...'
```

An API key acts as its owner, ownership and quotas still apply.
Changing email or password, managing API keys, and managing users
still require a session login. Endpoint details are in
[backend/README.md](backend/README.md).

## Runtime

There are two runtime modes:

- **Process**, runs directly without Docker. Suits any Linux
  server, including small ones. The RAM limit is watched by a monitor and the process
  is killed if it goes over the limit. A CPU limit below 100 percent
  lowers the process priority, it is not a hard cap.
- **Docker**, every server runs in a container with real RAM and CPU
  limits. Requires Docker on the host, the panel marks this mode
  unavailable when Docker is missing.

When the panel runs as root, process mode drops servers to the
`nobody` user. When `proot` is available, servers run inside a
restricted proot rootfs instead, with only their own workdir as
`/home/server` plus the system directories they need, so host paths
such as `/root` are not visible inside a server.

Process mode is proven running a real bot in production. Docker
mode code exists but has not been tested live yet.

## License

Gorvix is released under the [MIT License](LICENSE).

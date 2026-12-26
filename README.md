<img src="web/public/logo-g.svg" alt="Gorvix" width="72" />

# Gorvix

Panel manajemen server ringan dan fleksibel. Buat bot, aplikasi, website,
sampai game server. Jalan di server bagus, VPS kecil, laptop, bahkan
Android lokal.

Dua mode runtime: mode Docker untuk server normal, dan mode proses
langsung tanpa Docker untuk perangkat kecil (Android, laptop, VPS kentang).
Tahap 8 sudah jalan (backend 0.8.3): frontend ter-embed ke binary
backend, jadi panel jalan satu file satu port (API di `/api/*`, selain
itu UI-nya, fallback SPA), install satu perintah lewat `install.sh`
(download binary rilis GitHub, verifikasi checksum, password admin
acak tampil sekali, systemd service kalau tersedia atau nohup buat
Android/Termux/proot; aman dijalankan ulang buat upgrade), clone
server (owner/admin, salin config + isi folder kecuali `.gorvix.log`,
port baru, kena kuota owner), dan activity log (login, server
create/delete/start/stop/restart/clone, backup, kelola user/subuser,
API key; admin lihat semua, user cuma miliknya, 1000 terakhir
disimpan, password/key tidak pernah dicatat). Dari tahap 7: subuser
per server (owner/admin
bisa kasih akses ke user terdaftar lain dengan permission per fitur:
console.view, console.command, power.start/stop/restart, files.read,
files.write, backup, schedule, database; subuser tanpa permission
terkait kena 403, orang asing tetap 404 seolah servernya tidak ada,
edit limit dan hapus server tetap owner/admin saja), database SQLite
lokal per server (maksimal 5, file asli di data/databases/<id>/,
bisa didownload), dan egg custom (admin bisa import egg format
Gorvix atau Pterodactyl, docker_images/variables/startup {{VAR}}
di-mapping otomatis, lalu export lagi jadi JSON Gorvix, dan hapus egg
custom; egg bawaan tidak bisa dihapus atau ditimpa). Dari tahap 6:
backup per server (tar.gz isi
folder server kecuali .gorvix.log, maksimal 10 per server, download,
restore pas server berhenti dengan validasi arsip penuh: traversal,
symlink/hardlink, dan device ditolak sebelum folder server disentuh),
schedule cron 5 field per server (aksi restart/start/stop/backup/
command, timezone host, hasil run terakhir tercatat), API key
`gvx_...` buat akses API tanpa session (key cuma tampil sekali, yang
disimpan hash-nya; endpoint sensitif kayak ganti email/password, kelola
API key, dan kelola user tetap session-only), dan kirim command console
lewat HTTP. Dari tahap 5: role admin/user, tiap server ada
pemiliknya (user biasa cuma bisa lihat dan akses server sendiri atau
yang dia jadi subuser-nya, server orang lain jawab 404), kuota per user (jumlah server, total RAM, total
CPU; admin limit 0 = tanpa batas), admin bisa kelola user dan bikin
server buat user lain, dan tiap user bisa ganti email/password sendiri.
Fitur sebelumnya tetap jalan: bikin server dari egg, start/stop/restart, status,
resource usage, console realtime (log live + kirim command ke stdin
server, backlog 200 baris terakhir pas console dibuka), dan file manager
per server (list, edit teks sampai 1 MB, upload sampai 100 MB per file,
download, buat/rename/hapus file dan folder, path traversal dan symlink
keluar folder server ditolak, .gorvix.log disembunyikan dan dilindungi). Mode proses limit RAM-nya diawasi monitor (proses
dimatikan kalau lewat limit), limit CPU di bawah 100% menurunkan prioritas
proses via nice. Mode Docker dapat limit beneran dari --memory/--cpus,
dan kalau Docker tidak ada di host, panel menandainya tidak tersedia.

## Install (satu perintah)

Di Linux amd64/arm64, termasuk VPS kecil, laptop, dan Android
(Termux/proot):

```sh
curl -fsSL https://raw.githubusercontent.com/jochris/Gorvix/main/install.sh | sh
```

Script-nya download binary rilis terbaru dari GitHub (frontend sudah
ter-embed, satu port di `http://localhost:8080`), verifikasi checksum,
siapkan folder install (`/opt/gorvix` bila root, selain itu
`~/gorvix`) beserta `data/` dan egg `images/`, generate password
admin acak yang tampil sekali, lalu jalanin sebagai systemd service
kalau systemd beneran jalan, atau nohup + pidfile di
Android/Termux/proot. Kalau download gagal tapi Go + git ada, dia
build dari source. Jalankan ulang perintah yang sama buat upgrade:
data dan password lama tidak ditimpa.

Yang bisa diatur lewat env sebelum perintah di atas:
`GORVIX_INSTALL_DIR`, `GORVIX_VERSION` (mis. `v0.8.3`),
`GORVIX_ADDR`, `GORVIX_ADMIN_EMAIL`, `GORVIX_ADMIN_PASSWORD`.

## Struktur

```
gorvix/
├── backend/    Go + Echo + SQLite (frontend ter-embed di internal/webui)
├── web/        React + Vite + TypeScript + Tailwind
├── images/     egg images (base, python, nodejs, java, go, bun, whatsapp-bot, static-web, minecraft)
├── install.sh  installer satu perintah
├── Makefile    make build = frontend + embed + binary ./gorvix
└── data/       database lokal (tidak masuk git)
```

## Build dari source

```sh
make build   # npm build frontend, salin ke embed, compile ./gorvix
./gorvix     # satu port, default http://localhost:8080
```

Binary hasil build membaca env yang sama kayak backend di bawah;
tanpa env, path default-nya relatif ke folder `backend/` (mode dev),
jadi buat jalanin binary standalone atur `GORVIX_DB`,
`GORVIX_DATA_DIR`, dan `GORVIX_IMAGES_DIR` (atau pakai `install.sh`
yang sudah ngurusin itu).

## Jalanin backend (dev)

```sh
cd backend
go run ./cmd/gorvix
```

Backend jalan di `http://localhost:8080`.

Env yang bisa diatur:

| Env | Default | Keterangan |
| --- | --- | --- |
| `GORVIX_ADDR` | `:8080` | alamat listen backend |
| `GORVIX_DB` | `../data/gorvix.db` | file database SQLite |
| `GORVIX_ADMIN_EMAIL` | `admin@gorvix.local` | email admin pertama |
| `GORVIX_ADMIN_PASSWORD` | `gorvix-admin` | password admin pertama |
| `GORVIX_IMAGES_DIR` | `../images` | folder egg images |
| `GORVIX_DATA_DIR` | `../data` | folder data, server di `data/servers/<id>`, backup di `data/backups/<id>`, database di `data/databases/<id>` |

Admin pertama dibuat otomatis saat database masih kosong. Default password
di atas cuma buat development lokal, ganti lewat env sebelum dipakai beneran.

## Jalanin frontend (dev)

```sh
cd web
npm install
npm run dev
```

Frontend dev jalan di `http://localhost:5173` dan proxy `/api` ke
backend. Buat pemakaian beneran tidak perlu ini: frontend sudah
ter-embed di binary backend.

Login pakai admin di atas, atau yang kamu set lewat env.

## API key

Buat API key dari panel (pengaturan akun) atau lewat API pakai session
login; key utuhnya cuma tampil sekali. Habis itu API bisa diakses pakai
header `Authorization: Bearer`, misalnya buat script/CI:

```sh
curl localhost:8080/api/servers -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/restart -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/backups -H 'Authorization: Bearer gvx_...'
```

API key jalan sebagai pemiliknya (ownership dan kuota tetap berlaku),
tapi tidak bisa ganti email/password, bikin/cabut API key, atau kelola
user, itu tetap harus login session. Cabut key dari panel dan key-nya
langsung tidak bisa dipakai lagi.

## Tahapan

1. Fondasi: struktur, auth admin, dashboard kosong. Selesai.
2. Egg dan server: bikin server dari egg, start/stop/restart, resource usage. Selesai.
3. Console: log realtime dan kirim command. Selesai.
4. File manager. Selesai.
5. User dan permission, kuota server/RAM/CPU. Selesai.
6. Backup, schedule, API key, dokumentasi. Selesai.
7. Subuser + permission, database SQLite per server, egg custom
   (import/export). Selesai.
8. Frontend ter-embed satu binary satu port, install satu perintah
   (binary rilis + systemd/nohup), clone server, activity log.
   Selesai.

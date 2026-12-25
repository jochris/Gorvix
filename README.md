# Gorvix

Panel manajemen server ringan dan fleksibel. Buat bot, aplikasi, website,
sampai game server. Jalan di server bagus, VPS kecil, laptop, bahkan
Android lokal.

Dua mode runtime: mode Docker untuk server normal, dan mode proses
langsung tanpa Docker untuk perangkat kecil (Android, laptop, VPS kentang).
Tahap 7 sudah jalan (backend 0.7.0): subuser per server (owner/admin
bisa kasih akses ke user terdaftar lain dengan permission per fitur —
console.view, console.command, power.start/stop/restart, files.read,
files.write, backup, schedule, database; subuser tanpa permission
terkait kena 403, orang asing tetap 404 seolah servernya tidak ada,
edit limit dan hapus server tetap owner/admin saja), database SQLite
lokal per server (maksimal 5, file asli di data/databases/<id>/,
bisa didownload), dan egg custom (admin bisa import egg format
Gorvix atau Pterodactyl — docker_images/variables/startup {{VAR}}
di-mapping otomatis — export lagi jadi JSON Gorvix, dan hapus egg
custom; egg bawaan tidak bisa dihapus atau ditimpa). Dari tahap 6:
backup per server (tar.gz isi
folder server kecuali .gorvix.log, maksimal 10 per server, download,
restore pas server berhenti dengan validasi arsip penuh — traversal,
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

## Struktur

```
gorvix/
├── backend/    Go + Echo + SQLite
├── web/        React + Vite + TypeScript + Tailwind
├── images/     egg images (base, python, nodejs, java, go)
└── data/       database lokal (tidak masuk git)
```

## Jalanin backend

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

## Jalanin frontend

```sh
cd web
npm install
npm run dev
```

Frontend jalan di `http://localhost:5173` dan proxy `/api` ke backend.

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
user — itu tetap harus login session. Cabut key dari panel dan key-nya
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

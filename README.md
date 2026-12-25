# Gorvix

Panel manajemen server ringan dan fleksibel. Buat bot, aplikasi, website,
sampai game server. Jalan di server bagus, VPS kecil, laptop, bahkan
Android lokal.

Dua mode runtime direncanakan: mode Docker untuk server normal, dan mode
proses langsung tanpa Docker untuk perangkat kecil. Tahap 1 baru fondasi:
auth admin, dashboard, dan daftar egg.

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

## Tahapan

1. Fondasi: struktur, auth admin, dashboard kosong. Selesai.
2. Egg dan server: bikin server dari egg, start/stop/restart, resource usage.
3. Console: log realtime dan kirim command.
4. File manager.
5. User dan permission, limit CPU/RAM/disk.
6. Backup, schedule, API key, dokumentasi.

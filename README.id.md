<p align="center">
  <a href="README.md">English</a> | <a href="README.id.md">Bahasa Indonesia</a>
</p>

<p align="center">
  <img src="web/public/logo-g.svg" alt="Gorvix" width="96" />
</p>

<h1 align="center">Gorvix</h1>

<p align="center">
  Panel manajemen server yang ringan dan fleksibel, buat bot, aplikasi,
  website, sampai game server. Jalan di server Linux apa pun, besar
  atau kecil.
</p>

<p align="center">
  <img alt="Versi" src="https://img.shields.io/badge/versi-0.11.0-2ea44f" />
  <img alt="Backend" src="https://img.shields.io/badge/backend-Go-00ADD8?logo=go&logoColor=white" />
  <img alt="Frontend" src="https://img.shields.io/badge/frontend-React-61DAFB?logo=react&logoColor=black" />
  <img alt="Platform" src="https://img.shields.io/badge/platform-Linux%20amd64%20%7C%20arm64%20%7C%20armv7-FCC624?logo=linux&logoColor=black" />
</p>

Gorvix adalah panel server satu aplikasi, tanpa daemon terpisah.
Frontend sudah ter-embed ke binary backend, jadi panel jalan dari satu
file di satu port. Konsepnya mirip panel server pada umumnya, tapi
dibuat lebih sederhana dan bisa jalan di perangkat kecil.

## Tampilan

<table align="center">
  <tr>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/dashboard.png" alt="Dashboard Gorvix" width="280" />
      <br />
      <strong>Dashboard</strong>
    </td>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/console.png" alt="Console Gorvix dengan diagram CPU dan RAM" width="280" />
      <br />
      <strong>Console dan diagram pemakaian</strong>
    </td>
  </tr>
  <tr>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/editor.png" alt="Editor file Gorvix dengan syntax highlighting" width="280" />
      <br />
      <strong>Editor file</strong>
    </td>
    <td align="center" valign="top" width="50%">
      <img src="docs/screenshots/settings.png" alt="Pengaturan server Gorvix" width="280" />
      <br />
      <strong>Pengaturan server</strong>
    </td>
  </tr>
</table>

## Fitur

### Server

- User membuat server sendiri dari egg mana pun sesuai kuotanya, admin bisa membuatkan untuk owner mana pun
- Console realtime, log live, dan kirim command ke server
- Grafik pemakaian CPU dan RAM, uptime berjalan per detik
- Edit nama, startup command, limit RAM, dan limit CPU
- Clone server sendiri lengkap dengan isi foldernya
- Bahasa Indonesia dan English

### File

- File manager gaya panel server: upload, download, edit, rename, hapus
- Extract zip dan tar.gz, compress file atau folder jadi zip
- Pilih banyak file sekaligus buat pindah, compress, atau hapus
- Pindah file pakai path relatif seperti `../`

### Pengguna

- Role admin dan user, tiap server ada pemiliknya
- Kuota per user: jumlah server, total RAM, dan total CPU
- Subuser per server dengan permission per fitur
- Activity log buat melihat siapa melakukan apa

### Otomasi

- Backup tar.gz per server, download dan restore
- Schedule cron buat restart, start, stop, backup, atau command
- API key buat akses API dari script dan CI
- Database SQLite lokal per server

## Egg bawaan

| Egg | Kegunaan | Startup bawaan |
| --- | --- | --- |
| `base` | Ubuntu dasar, buat apa aja | `bash main.sh` |
| `nodejs` | Aplikasi dan bot Node.js | `node index.js` |
| `whatsapp-bot` | Bot WhatsApp dan Telegram, siap ffmpeg | `npm start` |
| `bun` | Runtime JS dan TS cepat | `bun run index.ts` |
| `python` | Aplikasi dan bot Python | `python3 main.py` |
| `go` | Aplikasi Go | `go run .` |
| `java` | Aplikasi Java | `java -jar server.jar` |
| `static-web` | Website statis | `python3 -m http.server` |
| `minecraft` | Server Minecraft Java | `java -jar server.jar nogui` |

Admin juga bisa import egg custom format Gorvix atau Pterodactyl,
export lagi jadi JSON, dan menghapus egg custom.

## Install

Satu perintah di server Linux amd64 atau arm64 apa pun:

```sh
curl -fsSL https://raw.githubusercontent.com/jochris/Gorvix/main/install.sh | sh
```

Installer akan:

1. Download binary rilis terbaru dari GitHub dan verifikasi checksum.
2. Menyiapkan folder install, data, dan egg bawaan.
3. Membuat password admin acak yang tampil sekali, simpan baik baik.
4. Menjalankan panel sebagai systemd service bila tersedia, atau
   nohup bila systemd tidak tersedia, misalnya di container atau
   Android lewat Termux atau proot.

Panel bisa dibuka di `http://localhost:8080`. Jalankan perintah yang
sama buat upgrade, data dan password lama tidak ditimpa.

Pengaturan installer lewat env: `GORVIX_INSTALL_DIR`, `GORVIX_VERSION`,
`GORVIX_ADDR`, `GORVIX_ADMIN_EMAIL`, dan `GORVIX_ADMIN_PASSWORD`.

## Jalan manual

Build dari source, butuh Go dan Node.js:

```sh
git clone https://github.com/jochris/Gorvix.git
cd Gorvix
make build
./gorvix
```

Mode development, backend dan frontend terpisah:

```sh
cd backend && go run ./cmd/gorvix
cd web && npm install && npm run dev
```

Backend jalan di port 8080, frontend dev di port 5173 dan proxy
`/api` ke backend.

## Konfigurasi

| Env | Default | Keterangan |
| --- | --- | --- |
| `GORVIX_ADDR` | `:8080` | Alamat listen panel |
| `GORVIX_DB` | `../data/gorvix.db` | File database SQLite |
| `GORVIX_DATA_DIR` | `../data` | Folder data server, backup, dan database |
| `GORVIX_IMAGES_DIR` | `images` di samping binary | Folder egg bawaan |
| `GORVIX_ADMIN_EMAIL` | `admin@gorvix.local` | Email admin pertama |
| `GORVIX_ADMIN_PASSWORD` | `gorvix-admin` | Password admin pertama |

Admin pertama dibuat otomatis saat database masih kosong. Password
bawaan hanya buat development lokal, ganti sebelum panel dipakai
beneran, apalagi kalau sudah online lewat domain.

## Struktur project

```text
gorvix/
├── backend/     Go, Echo, SQLite, frontend ter-embed
├── web/         React, Vite, TypeScript, Tailwind
├── images/      Egg bawaan
├── install.sh   Installer satu perintah
├── Makefile     Build frontend dan binary
└── data/        Data lokal, tidak masuk git
```

## API

Buat API key dari Settings di panel. Key utuhnya hanya tampil sekali,
yang disimpan di server hanya hash-nya. Pakai key lewat header
`Authorization: Bearer`:

```sh
curl localhost:8080/api/servers -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/restart -H 'Authorization: Bearer gvx_...'
curl -X POST localhost:8080/api/servers/<id>/backups -H 'Authorization: Bearer gvx_...'
```

API key berjalan sebagai pemiliknya, ownership dan kuota tetap
berlaku. Ganti email, password, kelola API key, dan kelola user tetap
harus login session. Detail endpoint ada di
[backend/README.md](backend/README.md).

## Runtime

Ada dua mode runtime:

- **Proses**, jalan langsung tanpa Docker. Cocok buat server Linux
  apa pun, termasuk yang kecil. Limit RAM diawasi monitor dan proses dimatikan kalau
  melewati limit. Limit CPU di bawah 100 persen menurunkan prioritas
  proses, bukan batas keras.
- **Docker**, tiap server jalan di container dengan limit RAM dan CPU
  beneran. Butuh Docker di host, panel menandai mode ini tidak
  tersedia kalau Docker tidak ada.

Kalau panel jalan sebagai root, mode proses menurunkan server ke
user `nobody`. Kalau `proot` tersedia, server jalan di dalam rootfs
proot terbatas, hanya workdir-nya sendiri sebagai `/home/server`
plus direktori sistem yang perlu, jadi path host seperti `/root`
tidak terlihat dari dalam server.

Mode proses sudah teruji jalanin bot beneran di produksi. Mode
Docker kodenya ada tapi belum teruji live.

## Lisensi

Gorvix dirilis di bawah [MIT License](LICENSE).

#!/bin/sh
# Installer Gorvix: satu perintah, satu binary, satu port.
#
#   curl -fsSL https://raw.githubusercontent.com/jochris/Gorvix/main/install.sh | sh
#
# Yang dilakukan:
#   1. Deteksi arch (amd64/arm64), download binary dari GitHub Release
#      jochris/Gorvix (gorvix-linux-<arch>) + egg images, verifikasi
#      sha256 kalau file checksum rilis tersedia.
#   2. Kalau download gagal tapi Go + git ada, build dari source.
#   3. Siapkan folder data/, generate password admin acak (tampil
#      sekali, cuma pas install pertama).
#   4. Filter target di awal (TARGET=vps|linux|termux), lalu cabang
#      jalaninnya mengikuti label itu:
#        vps    Linux + systemd beneran jalan -> systemd service
#        linux  Linux tanpa systemd           -> nohup + pidfile
#        termux Android/Termux/proot          -> nohup + pidfile
#
# Aman dijalankan ulang (upgrade): data/ dan password yang sudah ada
# tidak ditimpa, binary diganti lalu service di-restart.
#
# Env yang bisa diatur:
#   GORVIX_INSTALL_DIR    folder install (default /opt/gorvix bila
#                         root, selain itu ~/gorvix)
#   GORVIX_VERSION        tag rilis, mis. v0.8.0 (default: latest)
#   GORVIX_REPO           repo GitHub (default jochris/Gorvix)
#   GORVIX_ADDR           alamat listen (default :8080)
#   GORVIX_ADMIN_EMAIL    email admin pertama
#   GORVIX_ADMIN_PASSWORD password admin pertama (default: acak)
#   GORVIX_NO_START=1     install saja, jangan jalanin/restart
#   GORVIX_NO_SYSTEMD=1   paksa nohup walau systemd tersedia

set -eu

# === Umum: konfigurasi ============================================

REPO=${GORVIX_REPO:-jochris/Gorvix}
VERSION=${GORVIX_VERSION:-latest}
case $VERSION in
  latest|v*) ;;
  *) VERSION="v$VERSION" ;;
esac

# Nilai eksplisit dari env (kosong = tidak diatur); yang tersimpan di
# .gorvix-env dari install sebelumnya menang atas default.
RAW_ADDR=${GORVIX_ADDR:-}
RAW_EMAIL=${GORVIX_ADMIN_EMAIL:-}
RAW_PASSWORD=${GORVIX_ADMIN_PASSWORD:-}

TMP_DIR=""
cleanup() {
  if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
    rm -rf "$TMP_DIR"
  fi
}
trap cleanup EXIT INT TERM

say() { printf '%s\n' "$*"; }
warn() { printf 'peringatan: %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# === Deteksi target: vps | linux | termux ==========================
# Satu-satunya tempat deteksi platform. Bagian lain tinggal membaca
# TARGET, tidak deteksi ulang sendiri-sendiri.

[ "$(uname -s)" = "Linux" ] || die "Gorvix cuma mendukung Linux (termasuk Android/Termux/proot)."

case $(uname -m) in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) ARCH="" ;;
esac

IS_ROOT=0
[ "$(id -u)" = "0" ] && IS_ROOT=1

# Sinyal Android/Termux/proot: systemd tidak akan jalan di sini.
IS_TERMUX=0
case ${PREFIX:-} in
  *com.termux*) IS_TERMUX=1 ;;
esac
[ -d /data/data/com.termux ] && IS_TERMUX=1
[ -f /system/build.prop ] && IS_TERMUX=1
[ -n "${PROOT_L2S_DIR:-}" ] && IS_TERMUX=1
if [ -r /proc/self/status ] && grep -qi 'proot' /proc/self/status 2>/dev/null; then
  IS_TERMUX=1
fi

# systemd beneran jalan (bukan sekadar binary-nya ada di proot).
HAS_SYSTEMD=0
if [ "${GORVIX_NO_SYSTEMD:-}" != "1" ] \
   && command -v systemctl >/dev/null 2>&1 \
   && [ -d /run/systemd/system ]; then
  HAS_SYSTEMD=1
fi

if [ "$IS_TERMUX" = "1" ]; then
  TARGET=termux
  TARGET_LABEL="Android / Termux / proot"
elif [ "$HAS_SYSTEMD" = "1" ]; then
  TARGET=vps
  TARGET_LABEL="VPS / Linux systemd"
else
  TARGET=linux
  TARGET_LABEL="Linux tanpa systemd"
fi
say "Target terdeteksi: $TARGET ($TARGET_LABEL)"

# === Umum: folder install & akun admin ============================

if [ -n "${GORVIX_INSTALL_DIR:-}" ]; then
  INSTALL_DIR=$GORVIX_INSTALL_DIR
elif [ "$IS_ROOT" = "1" ] && [ "$TARGET" != "termux" ]; then
  INSTALL_DIR=/opt/gorvix
elif [ -n "${HOME:-}" ]; then
  INSTALL_DIR=$HOME/gorvix
else
  die "HOME tidak diketahui; atur GORVIX_INSTALL_DIR."
fi

mkdir -p "$INSTALL_DIR/data" || die "tidak bisa membuat $INSTALL_DIR"
# Path absolut biar env file tetap valid dari working directory mana pun.
INSTALL_DIR=$(cd "$INSTALL_DIR" && pwd)
BIN=$INSTALL_DIR/gorvix
ENV_FILE=$INSTALL_DIR/.gorvix-env
DB_FILE=$INSTALL_DIR/data/gorvix.db

FIRST_INSTALL=1
[ -f "$DB_FILE" ] && FIRST_INSTALL=0

stored() {
  # stored KEY -> nilai dari .gorvix-env (kosong kalau tidak ada)
  if [ -f "$ENV_FILE" ]; then
    sed -n "s/^$1=//p" "$ENV_FILE" | head -n 1
  fi
}

ADDR=${RAW_ADDR:-$(stored GORVIX_ADDR)}
ADDR=${ADDR:-:8080}
ADMIN_EMAIL=${RAW_EMAIL:-$(stored GORVIX_ADMIN_EMAIL)}
ADMIN_EMAIL=${ADMIN_EMAIL:-admin@gorvix.local}
PORT=${ADDR##*:}
case $PORT in
  ''|*[!0-9]*) PORT=8080 ;;
esac
HOST=${ADDR%:*}
case $HOST in
  ''|0.0.0.0|'[::]') HOST=127.0.0.1 ;;
esac

# Password: dari env > tersimpan > generate (cuma kalau DB belum ada;
# kalau DB sudah ada password env tidak dipakai lagi buat apa-apa).
ADMIN_PASSWORD=$RAW_PASSWORD
GENERATED_PASSWORD=""
if [ -z "$ADMIN_PASSWORD" ]; then
  ADMIN_PASSWORD=$(stored GORVIX_ADMIN_PASSWORD)
fi
if [ -z "$ADMIN_PASSWORD" ] && [ "$FIRST_INSTALL" = "1" ]; then
  ADMIN_PASSWORD=$(tr -dc 'A-Za-z0-9' < /dev/urandom | head -c 20)
  [ -n "$ADMIN_PASSWORD" ] || die "gagal generate password; atur GORVIX_ADMIN_PASSWORD."
  GENERATED_PASSWORD=$ADMIN_PASSWORD
fi

# === Umum: download / build =======================================

fetch() {
  # fetch URL DEST
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 -o "$2" "$1" </dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1" </dev/null
  else
    return 1
  fi
}

release_base() {
  if [ "$VERSION" = "latest" ]; then
    printf 'https://github.com/%s/releases/latest/download' "$REPO"
  else
    printf 'https://github.com/%s/releases/download/%s' "$REPO" "$VERSION"
  fi
}

verify_checksum() {
  # verify_checksum FILE ASSET_NAME SUMS_FILE
  command -v sha256sum >/dev/null 2>&1 || return 0
  expected=$(grep -E "[[:space:]]$2\$" "$3" 2>/dev/null | awk '{print $1}' | head -n 1)
  [ -n "$expected" ] || return 0
  actual=$(sha256sum "$1" | awk '{print $1}')
  [ "$actual" = "$expected" ] || die "checksum $2 tidak cocok (download rusak atau dimanipulasi)."
}

download_release() {
  [ -n "$ARCH" ] || return 1
  base=$(release_base)
  asset="gorvix-linux-$ARCH"
  say "Download $asset ($VERSION) dari github.com/$REPO ..."
  fetch "$base/$asset" "$INSTALL_DIR/.gorvix.new" || return 1
  [ -s "$INSTALL_DIR/.gorvix.new" ] || return 1
  if fetch "$base/sha256sums.txt" "$INSTALL_DIR/.sha256sums.txt"; then
    verify_checksum "$INSTALL_DIR/.gorvix.new" "$asset" "$INSTALL_DIR/.sha256sums.txt"
    rm -f "$INSTALL_DIR/.sha256sums.txt"
  else
    warn "sha256sums.txt tidak tersedia di rilis ini; lanjut tanpa verifikasi checksum."
  fi
  chmod +x "$INSTALL_DIR/.gorvix.new"
  mv -f "$INSTALL_DIR/.gorvix.new" "$BIN"
}

download_images() {
  # Egg bawaan; jangan timpa images/ yang sudah ada isinya.
  if [ -d "$INSTALL_DIR/images" ] && [ -n "$(ls -A "$INSTALL_DIR/images" 2>/dev/null)" ]; then
    return 0
  fi
  base=$(release_base)
  if fetch "$base/gorvix-images.tar.gz" "$INSTALL_DIR/.images.tar.gz"; then
    mkdir -p "$INSTALL_DIR/images"
    if tar -xzf "$INSTALL_DIR/.images.tar.gz" -C "$INSTALL_DIR/images" 2>/dev/null; then
      rm -f "$INSTALL_DIR/.images.tar.gz"
      return 0
    fi
    rm -f "$INSTALL_DIR/.images.tar.gz"
  fi
  return 1
}

build_from_source() {
  command -v git >/dev/null 2>&1 && command -v go >/dev/null 2>&1 || return 1
  say "Build dari source (github.com/$REPO) ..."
  TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/gorvix-install.XXXXXX")
  if [ "$VERSION" = "latest" ]; then
    git clone --depth 1 "https://github.com/$REPO.git" "$TMP_DIR/src" </dev/null || return 1
  else
    git clone --depth 1 --branch "$VERSION" "https://github.com/$REPO.git" "$TMP_DIR/src" </dev/null || return 1
  fi
  # Frontend di-embed; tanpa npm binary tetap jalan pakai placeholder.
  if command -v npm >/dev/null 2>&1; then
    if (cd "$TMP_DIR/src/web" && npm ci </dev/null && npm run build </dev/null) \
       && [ -f "$TMP_DIR/src/web/dist/index.html" ]; then
      rm -rf "$TMP_DIR/src/backend/internal/webui/dist"
      mkdir -p "$TMP_DIR/src/backend/internal/webui/dist"
      cp -R "$TMP_DIR/src/web/dist/." "$TMP_DIR/src/backend/internal/webui/dist/"
    else
      warn "build frontend gagal; binary pakai placeholder UI (API tetap jalan)."
    fi
  else
    warn "npm tidak ada; binary pakai placeholder UI (API tetap jalan)."
  fi
  (cd "$TMP_DIR/src/backend" && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
      -o "$INSTALL_DIR/.gorvix.new" ./cmd/gorvix </dev/null) || return 1
  chmod +x "$INSTALL_DIR/.gorvix.new"
  mv -f "$INSTALL_DIR/.gorvix.new" "$BIN"
  # Egg bawaan dari clone, kalau belum ada.
  if [ ! -d "$INSTALL_DIR/images" ] || [ -z "$(ls -A "$INSTALL_DIR/images" 2>/dev/null)" ]; then
    mkdir -p "$INSTALL_DIR/images"
    cp -R "$TMP_DIR/src/images/." "$INSTALL_DIR/images/" 2>/dev/null || true
  fi
  rm -rf "$TMP_DIR"
  TMP_DIR=""
}

if ! download_release; then
  rm -f "$INSTALL_DIR/.gorvix.new"
  if [ -z "$ARCH" ]; then
    warn "arch $(uname -m) tidak ada binary rilisnya; coba build dari source."
  else
    warn "download binary rilis gagal; coba build dari source."
  fi
  build_from_source || die "download gagal dan build dari source tidak bisa (butuh Go + git, atau periksa koneksi/versi rilis)."
fi
download_images || warn "egg images tidak terdownload; egg bawaan kosong sampai folder $INSTALL_DIR/images diisi (egg custom tetap bisa diimport)."

# === Umum: env file + run.sh ======================================

# .gorvix-env dibaca systemd (EnvironmentFile) dan disimpan 600 karena
# memuat password admin pertama. run.sh buat jalanin manual (nohup).
{
  printf 'GORVIX_ADDR=%s\n' "$ADDR"
  printf 'GORVIX_DB=%s\n' "$DB_FILE"
  printf 'GORVIX_DATA_DIR=%s\n' "$INSTALL_DIR/data"
  printf 'GORVIX_IMAGES_DIR=%s\n' "$INSTALL_DIR/images"
  printf 'GORVIX_ADMIN_EMAIL=%s\n' "$ADMIN_EMAIL"
  if [ -n "$ADMIN_PASSWORD" ]; then
    printf 'GORVIX_ADMIN_PASSWORD=%s\n' "$ADMIN_PASSWORD"
  fi
} > "$ENV_FILE"
chmod 600 "$ENV_FILE"

quote() {
  printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}
{
  printf '#!/bin/sh\n# Jalanin Gorvix manual (foreground). Ctrl+C buat berhenti.\n'
  printf 'cd %s || exit 1\n' "$(quote "$INSTALL_DIR")"
  printf 'GORVIX_ADDR=%s\n' "$(quote "$ADDR")"
  printf 'GORVIX_DB=%s\n' "$(quote "$DB_FILE")"
  printf 'GORVIX_DATA_DIR=%s\n' "$(quote "$INSTALL_DIR/data")"
  printf 'GORVIX_IMAGES_DIR=%s\n' "$(quote "$INSTALL_DIR/images")"
  printf 'GORVIX_ADMIN_EMAIL=%s\n' "$(quote "$ADMIN_EMAIL")"
  if [ -n "$ADMIN_PASSWORD" ]; then
    printf 'GORVIX_ADMIN_PASSWORD=%s\n' "$(quote "$ADMIN_PASSWORD")"
  fi
  printf 'export GORVIX_ADDR GORVIX_DB GORVIX_DATA_DIR GORVIX_IMAGES_DIR GORVIX_ADMIN_EMAIL'
  [ -n "$ADMIN_PASSWORD" ] && printf ' GORVIX_ADMIN_PASSWORD'
  printf '\nexec ./gorvix\n'
} > "$INSTALL_DIR/run.sh"
chmod 700 "$INSTALL_DIR/run.sh"

# === Umum: cek kesehatan ==========================================

health_ok() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsS "http://$HOST:$PORT/api/health" >/dev/null 2>&1 </dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O /dev/null "http://$HOST:$PORT/api/health" </dev/null
  else
    return 1
  fi
}

wait_healthy() {
  i=0
  while [ "$i" -lt 40 ]; do
    health_ok && return 0
    i=$((i + 1))
    sleep 0.5 2>/dev/null || sleep 1
  done
  return 1
}

# === VPS / Linux systemd ==========================================

start_systemd() {
  if [ "$IS_ROOT" = "1" ]; then
    unit_dir=/etc/systemd/system
    systemctl_cmd="systemctl"
  else
    unit_dir=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
    systemctl_cmd="systemctl --user"
  fi
  mkdir -p "$unit_dir" || return 1
  {
    printf '[Unit]\nDescription=Gorvix panel\nAfter=network.target\n\n'
    printf '[Service]\nType=simple\n'
    printf 'WorkingDirectory=%s\n' "$INSTALL_DIR"
    printf 'EnvironmentFile=%s\n' "$ENV_FILE"
    printf 'ExecStart=%s\n' "$BIN"
    printf 'Restart=on-failure\nRestartSec=2\n\n'
    printf '[Install]\nWantedBy=%s\n' "$([ "$IS_ROOT" = "1" ] && printf 'multi-user.target' || printf 'default.target')"
  } > "$unit_dir/gorvix.service" || return 1
  # shellcheck disable=SC2086
  $systemctl_cmd daemon-reload </dev/null || return 1
  # shellcheck disable=SC2086
  $systemctl_cmd enable gorvix </dev/null >/dev/null 2>&1 || true
  # restart sekalian buat upgrade; start kalau belum pernah jalan.
  # shellcheck disable=SC2086
  $systemctl_cmd restart gorvix </dev/null || return 1
  SYSTEMD_CMD=$systemctl_cmd
}

# === Linux tanpa systemd + Android/Termux/proot: nohup ============

start_nohup() {
  pid_file=$INSTALL_DIR/gorvix.pid
  if [ -f "$pid_file" ]; then
    old_pid=$(cat "$pid_file" 2>/dev/null || true)
    case $old_pid in
      ''|*[!0-9]*) old_pid="" ;;
    esac
    if [ -n "$old_pid" ] && kill -0 "$old_pid" 2>/dev/null; then
      # Cuma bunuh kalau memang proses gorvix dari folder ini.
      if [ ! -r "/proc/$old_pid/cmdline" ] \
         || tr '\0' ' ' < "/proc/$old_pid/cmdline" 2>/dev/null | grep -q 'gorvix'; then
        kill "$old_pid" 2>/dev/null || true
        i=0
        while kill -0 "$old_pid" 2>/dev/null && [ "$i" -lt 20 ]; do
          i=$((i + 1))
          sleep 0.5 2>/dev/null || sleep 1
        done
      fi
    fi
  fi
  (
    cd "$INSTALL_DIR" || exit 1
    GORVIX_ADDR=$ADDR \
    GORVIX_DB=$DB_FILE \
    GORVIX_DATA_DIR=$INSTALL_DIR/data \
    GORVIX_IMAGES_DIR=$INSTALL_DIR/images \
    GORVIX_ADMIN_EMAIL=$ADMIN_EMAIL \
    GORVIX_ADMIN_PASSWORD=$ADMIN_PASSWORD \
      nohup ./gorvix >> "$INSTALL_DIR/gorvix.log" 2>&1 &
    printf '%s\n' "$!" > "$pid_file"
  )
}

# === Menjalankan sesuai target =====================================

MODE=""
SYSTEMD_CMD=""
if [ "${GORVIX_NO_START:-}" = "1" ]; then
  MODE=none
elif [ "$TARGET" = "vps" ]; then
  if start_systemd; then
    MODE=systemd
  else
    warn "systemd service gagal dibuat/dijalankan; fallback nohup."
    start_nohup
    MODE=nohup
  fi
else
  start_nohup
  MODE=nohup
fi

if [ "$MODE" != "none" ]; then
  if wait_healthy; then
    say "Gorvix jalan di http://localhost:$PORT"
  else
    warn "Gorvix belum menjawab di http://$HOST:$PORT/api/health."
    if [ "$MODE" = "systemd" ]; then
      warn "cek: $SYSTEMD_CMD status gorvix; journalctl -u gorvix -n 50"
    else
      warn "cek log: tail -n 50 $INSTALL_DIR/gorvix.log"
    fi
    exit 1
  fi
fi

# === Ringkasan =====================================================

say ""
say "Gorvix terinstall di $INSTALL_DIR (target: $TARGET)"
say "  URL   : http://localhost:$PORT"
say "  Email : $ADMIN_EMAIL"
if [ -n "$GENERATED_PASSWORD" ]; then
  say "  Password admin (cuma tampil sekali ini, simpan baik-baik): $GENERATED_PASSWORD"
elif [ "$FIRST_INSTALL" = "1" ] && [ -n "$RAW_PASSWORD" ]; then
  say "  Password admin: sesuai GORVIX_ADMIN_PASSWORD yang kamu atur."
elif [ "$FIRST_INSTALL" = "0" ]; then
  say "  Password admin: tidak diubah (data lama dipakai lagi)."
fi
case $MODE in
  systemd)
    say "  Service: $SYSTEMD_CMD status|restart|stop gorvix"
    if [ "$IS_ROOT" = "0" ]; then
      say "  Biar tetap jalan setelah logout: loginctl enable-linger ${USER:-$(id -un)}"
    fi
    ;;
  nohup)
    say "  Proses: nohup, pid di $INSTALL_DIR/gorvix.pid, log di $INSTALL_DIR/gorvix.log"
    say "  Restart manual: kill \$(cat $INSTALL_DIR/gorvix.pid), lalu $INSTALL_DIR/run.sh"
    ;;
  none)
    say "  Belum dijalankan (GORVIX_NO_START=1). Jalanin: $INSTALL_DIR/run.sh"
    ;;
esac
if [ "$TARGET" = "termux" ]; then
  say ""
  say "Catatan Android/Termux/proot:"
  say "  - systemd tidak dipakai di sini; Gorvix jalan via nohup di dalam sesi ini."
  say "  - Jaga sesi Termux/proot tetap hidup; di Termux jalankan termux-wake-lock"
  say "    biar Android tidak membunuh prosesnya, dan matikan battery optimization"
  say "    buat Termux."
  say "  - Dari perangkat lain di jaringan yang sama: http://<IP-perangkat-ini>:$PORT"
  say "    (mis. IP Tailscale/LAN). Mode proses (tanpa Docker) yang cocok di sini."
fi
say ""
say "Setelah login pertama, ganti password admin dari pengaturan akun."

#!/bin/sh

set -eu

REPO=${GORVIX_REPO:-jochris/Gorvix}
VERSION=${GORVIX_VERSION:-latest}
case $VERSION in
  latest|v*) ;;
  *) VERSION="v$VERSION" ;;
esac

RAW_ADDR=${GORVIX_ADDR:-}
RAW_PORT=${GORVIX_PORT:-}
RAW_EMAIL=${GORVIX_ADMIN_EMAIL:-}
RAW_PASSWORD=${GORVIX_ADMIN_PASSWORD:-}
RAW_RUNTIME=${GORVIX_RUNTIME:-}
RAW_INSTALL_DOCKER=${GORVIX_INSTALL_DOCKER:-}
ASSUME_YES=0
[ "${GORVIX_YES:-}" = "1" ] && ASSUME_YES=1
for arg in "$@"; do
  case $arg in
    --yes|-y) ASSUME_YES=1 ;;
  esac
done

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

cat <<'EOF'
   ____                  _
  / ___| ___  _ ____   _(_)_  __
 | |  _ / _ \| '__\ \ / / \ \/ /
 | |_| | (_) | |   \ V /| |>  <
  \____|\___/|_|    \_/ |_/_/\_\

  Lightweight, flexible server management panel
EOF
say ""

INTERACTIVE=0
if [ "$ASSUME_YES" = "1" ]; then
  INTERACTIVE=0
elif [ -t 0 ]; then
  exec 3<&0
  INTERACTIVE=1
else
  case $0 in
    install.sh|*/install.sh)
      exec 3<&0
      INTERACTIVE=1
      ;;
    *)
      if (exec 3</dev/tty) 2>/dev/null; then
        exec 3</dev/tty
        INTERACTIVE=1
      fi
      ;;
  esac
fi

ANSWER=""
ask() {
  ANSWER=$2
  [ "$INTERACTIVE" = "1" ] || return 0
  printf '%s [%s]: ' "$1" "$2"
  if IFS= read -r reply <&3; then
    [ -n "$reply" ] && ANSWER=$reply
  else
    INTERACTIVE=0
  fi
}

ask_yes_no() {
  while :; do
    ask "$1 (y/n)" "$2"
    case $ANSWER in
      y|Y|yes|YES|ya|YA|1) ANSWER=1; return 0 ;;
      n|N|no|NO|tidak|TIDAK|0) ANSWER=0; return 0 ;;
      *) [ "$INTERACTIVE" = "1" ] || { ANSWER=0; return 0; }
         say "Jawab y atau n ya." ;;
    esac
  done
}

[ "$(uname -s)" = "Linux" ] || die "Gorvix cuma mendukung server Linux."

case $(uname -m) in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) ARCH="" ;;
esac

IS_ROOT=0
[ "$(id -u)" = "0" ] && IS_ROOT=1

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

if [ -n "${GORVIX_INSTALL_DIR:-}" ]; then
  DEFAULT_INSTALL_DIR=$GORVIX_INSTALL_DIR
elif [ "$IS_ROOT" = "1" ] && [ "$TARGET" != "termux" ]; then
  DEFAULT_INSTALL_DIR=/opt/gorvix
elif [ -n "${HOME:-}" ]; then
  DEFAULT_INSTALL_DIR=$HOME/gorvix
else
  die "HOME tidak diketahui; atur GORVIX_INSTALL_DIR."
fi

stored_peek() {
  if [ -f "$DEFAULT_INSTALL_DIR/.gorvix-env" ]; then
    sed -n "s/^$1=//p" "$DEFAULT_INSTALL_DIR/.gorvix-env" | head -n 1
  fi
}

HAS_DOCKER=0
command -v docker >/dev/null 2>&1 && HAS_DOCKER=1

RUNTIME=${RAW_RUNTIME:-$(stored_peek GORVIX_RUNTIME)}
if [ -z "$RUNTIME" ]; then
  if [ "$HAS_DOCKER" = "1" ] && [ "$TARGET" != "termux" ]; then
    RUNTIME=docker
  else
    RUNTIME=process
  fi
fi
case $RUNTIME in
  docker|process) ;;
  *) die "GORVIX_RUNTIME harus docker atau process." ;;
esac
if [ "$TARGET" = "termux" ]; then
  if [ "$RUNTIME" = "docker" ]; then
    warn "Docker tidak bisa jalan di Android/Termux/proot, pakai mode proses."
  fi
  RUNTIME=process
  say "Mode runtime: proses (Docker tidak tersedia di target ini)"
elif [ -z "$RAW_RUNTIME" ]; then
  while :; do
    ask "Mode runtime server, docker atau process" "$RUNTIME"
    case $ANSWER in
      docker|process) RUNTIME=$ANSWER; break ;;
      *) say "Pilih docker atau process ya." ;;
    esac
  done
fi

INSTALL_DOCKER=0
if [ "$RUNTIME" = "docker" ]; then
  if [ "$HAS_DOCKER" = "1" ]; then
    say "Docker sudah terpasang, langsung dipakai."
  elif [ "$IS_ROOT" = "1" ] && [ "$TARGET" != "termux" ]; then
    case $RAW_INSTALL_DOCKER in
      1) INSTALL_DOCKER=1 ;;
      0) INSTALL_DOCKER=0 ;;
      "")
        ask_yes_no "Docker belum terpasang, pasang sekalian pakai script resmi get.docker.com" "y"
        INSTALL_DOCKER=$ANSWER
        ;;
      *) die "GORVIX_INSTALL_DOCKER harus 1 atau 0." ;;
    esac
    if [ "$INSTALL_DOCKER" = "0" ]; then
      warn "Docker tidak dipasang, fallback ke mode proses."
      RUNTIME=process
    fi
  else
    warn "Docker belum terpasang dan installer tidak jalan sebagai root, fallback ke mode proses."
    RUNTIME=process
  fi
fi

PORT=$RAW_PORT
if [ -z "$PORT" ] && [ -n "$RAW_ADDR" ]; then
  PORT=${RAW_ADDR##*:}
fi
if [ -z "$PORT" ]; then
  stored_addr=$(stored_peek GORVIX_ADDR)
  [ -n "$stored_addr" ] && PORT=${stored_addr##*:}
fi
PORT=${PORT:-8080}
if [ -z "$RAW_PORT" ] && [ -z "$RAW_ADDR" ]; then
  while :; do
    ask "Port panel" "$PORT"
    case $ANSWER in
      ''|*[!0-9]*) say "Port harus angka ya." ;;
      *)
        if [ "$ANSWER" -ge 1 ] && [ "$ANSWER" -le 65535 ]; then
          PORT=$ANSWER
          break
        fi
        say "Port harus antara 1 dan 65535 ya."
        ;;
    esac
  done
fi
case $PORT in
  ''|*[!0-9]*) die "Port tidak valid: $PORT" ;;
esac
if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  die "Port harus antara 1 dan 65535."
fi

ADMIN_EMAIL=${RAW_EMAIL:-$(stored_peek GORVIX_ADMIN_EMAIL)}
ADMIN_EMAIL=${ADMIN_EMAIL:-admin@gorvix.local}
if [ -z "$RAW_EMAIL" ]; then
  while :; do
    ask "Email admin" "$ADMIN_EMAIL"
    case $ANSWER in
      *@*.*) ADMIN_EMAIL=$ANSWER; break ;;
      *) say "Emailnya kelihatan tidak valid, coba lagi ya." ;;
    esac
  done
fi
case $ADMIN_EMAIL in
  *@*.*) ;;
  *) die "Email admin tidak valid: $ADMIN_EMAIL" ;;
esac

INSTALL_DIR=$DEFAULT_INSTALL_DIR
if [ -z "${GORVIX_INSTALL_DIR:-}" ]; then
  ask "Folder install" "$INSTALL_DIR"
  INSTALL_DIR=$ANSWER
fi

START_NOW=1
case ${GORVIX_NO_START:-} in
  1) START_NOW=0 ;;
  0) START_NOW=1 ;;
  "")
    ask_yes_no "Langsung jalankan Gorvix setelah install" "y"
    START_NOW=$ANSWER
    ;;
  *) die "GORVIX_NO_START harus 1 atau 0." ;;
esac

if [ -n "$RAW_ADDR" ]; then
  ADDR=$RAW_ADDR
else
  ADDR=":$PORT"
fi
HOST=${ADDR%:*}
case $HOST in
  ''|0.0.0.0|'[::]') HOST=127.0.0.1 ;;
esac

say ""
say "Ringkasan install:"
say "  Target  : $TARGET ($TARGET_LABEL)"
say "  Runtime : $RUNTIME"
if [ "$INSTALL_DOCKER" = "1" ]; then
  say "  Docker  : dipasang sekalian via get.docker.com"
fi
say "  Port    : $PORT"
say "  Email   : $ADMIN_EMAIL"
say "  Folder  : $INSTALL_DIR"
if [ "$START_NOW" = "1" ]; then
  say "  Jalan   : langsung setelah install"
else
  say "  Jalan   : tidak, jalanin manual nanti"
fi

if [ "$INTERACTIVE" = "1" ] && [ "$ASSUME_YES" = "0" ]; then
  ask_yes_no "Lanjut install dengan pilihan ini" "y"
  [ "$ANSWER" = "1" ] || die "Install dibatalkan."
fi

fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 -o "$2" "$1" </dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1" </dev/null
  else
    return 1
  fi
}

install_docker() {
  say "Memasang Docker via get.docker.com ..."
  docker_script=$(mktemp "${TMPDIR:-/tmp}/gorvix-docker.XXXXXX") || return 1
  if ! fetch "https://get.docker.com" "$docker_script"; then
    rm -f "$docker_script"
    return 1
  fi
  if sh "$docker_script" </dev/null; then
    rm -f "$docker_script"
  else
    rm -f "$docker_script"
    return 1
  fi
  if [ "$HAS_SYSTEMD" = "1" ]; then
    systemctl enable --now docker </dev/null >/dev/null 2>&1 || true
  fi
  command -v docker >/dev/null 2>&1
}

if [ "$INSTALL_DOCKER" = "1" ]; then
  if install_docker; then
    HAS_DOCKER=1
    say "Docker terpasang dan siap dipakai."
  else
    warn "Pasang Docker gagal, fallback ke mode proses."
    RUNTIME=process
  fi
fi

mkdir -p "$INSTALL_DIR/data" || die "tidak bisa membuat $INSTALL_DIR"
INSTALL_DIR=$(cd "$INSTALL_DIR" && pwd)
BIN=$INSTALL_DIR/gorvix
ENV_FILE=$INSTALL_DIR/.gorvix-env
DB_FILE=$INSTALL_DIR/data/gorvix.db

FIRST_INSTALL=1
[ -f "$DB_FILE" ] && FIRST_INSTALL=0

stored() {
  if [ -f "$ENV_FILE" ]; then
    sed -n "s/^$1=//p" "$ENV_FILE" | head -n 1
  fi
}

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

release_base() {
  if [ "$VERSION" = "latest" ]; then
    printf 'https://github.com/%s/releases/latest/download' "$REPO"
  else
    printf 'https://github.com/%s/releases/download/%s' "$REPO" "$VERSION"
  fi
}

verify_checksum() {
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

{
  printf 'GORVIX_ADDR=%s\n' "$ADDR"
  printf 'GORVIX_DB=%s\n' "$DB_FILE"
  printf 'GORVIX_DATA_DIR=%s\n' "$INSTALL_DIR/data"
  printf 'GORVIX_IMAGES_DIR=%s\n' "$INSTALL_DIR/images"
  printf 'GORVIX_RUNTIME=%s\n' "$RUNTIME"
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
  printf '#!/bin/sh\n'
  printf 'cd %s || exit 1\n' "$(quote "$INSTALL_DIR")"
  printf 'GORVIX_ADDR=%s\n' "$(quote "$ADDR")"
  printf 'GORVIX_DB=%s\n' "$(quote "$DB_FILE")"
  printf 'GORVIX_DATA_DIR=%s\n' "$(quote "$INSTALL_DIR/data")"
  printf 'GORVIX_IMAGES_DIR=%s\n' "$(quote "$INSTALL_DIR/images")"
  printf 'GORVIX_RUNTIME=%s\n' "$(quote "$RUNTIME")"
  printf 'GORVIX_ADMIN_EMAIL=%s\n' "$(quote "$ADMIN_EMAIL")"
  if [ -n "$ADMIN_PASSWORD" ]; then
    printf 'GORVIX_ADMIN_PASSWORD=%s\n' "$(quote "$ADMIN_PASSWORD")"
  fi
  printf 'export GORVIX_ADDR GORVIX_DB GORVIX_DATA_DIR GORVIX_IMAGES_DIR GORVIX_RUNTIME GORVIX_ADMIN_EMAIL'
  [ -n "$ADMIN_PASSWORD" ] && printf ' GORVIX_ADMIN_PASSWORD'
  printf '\nexec ./gorvix\n'
} > "$INSTALL_DIR/run.sh"
chmod 700 "$INSTALL_DIR/run.sh"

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
  $systemctl_cmd daemon-reload </dev/null || return 1
  $systemctl_cmd enable gorvix </dev/null >/dev/null 2>&1 || true
  $systemctl_cmd restart gorvix </dev/null || return 1
  SYSTEMD_CMD=$systemctl_cmd
}

start_nohup() {
  pid_file=$INSTALL_DIR/gorvix.pid
  if [ -f "$pid_file" ]; then
    old_pid=$(cat "$pid_file" 2>/dev/null || true)
    case $old_pid in
      ''|*[!0-9]*) old_pid="" ;;
    esac
    if [ -n "$old_pid" ] && kill -0 "$old_pid" 2>/dev/null; then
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
    GORVIX_RUNTIME=$RUNTIME \
    GORVIX_ADMIN_EMAIL=$ADMIN_EMAIL \
    GORVIX_ADMIN_PASSWORD=$ADMIN_PASSWORD \
      nohup ./gorvix >> "$INSTALL_DIR/gorvix.log" 2>&1 &
    printf '%s\n' "$!" > "$pid_file"
  )
}

MODE=""
SYSTEMD_CMD=""
if [ "$START_NOW" = "0" ]; then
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

say ""
say "Gorvix terinstall di $INSTALL_DIR (target: $TARGET)"
say "  URL     : http://localhost:$PORT"
say "  Email   : $ADMIN_EMAIL"
say "  Runtime : $RUNTIME (dipilih juga saat buat server di panel)"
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
    say "  Belum dijalankan. Jalanin: $INSTALL_DIR/run.sh"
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

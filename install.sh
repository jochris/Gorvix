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
RAW_LANG=${GORVIX_LANG:-}
ASSUME_YES=0
[ "${GORVIX_YES:-}" = "1" ] && ASSUME_YES=1
for arg in "$@"; do
  case $arg in
    --yes|-y) ASSUME_YES=1 ;;
  esac
done

TMP_DIR=""
DOCKER_SCRIPT=""
INSTALL_DIR=""
CANCEL_MSG="Install cancelled. / Install dibatalkan."
cleanup() {
  if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
    rm -rf "$TMP_DIR"
  fi
  if [ -n "$DOCKER_SCRIPT" ]; then
    rm -f "$DOCKER_SCRIPT"
  fi
  if [ -n "$INSTALL_DIR" ]; then
    rm -f "$INSTALL_DIR/.gorvix.new" "$INSTALL_DIR/.sha256sums.txt" "$INSTALL_DIR/.images.tar.gz"
  fi
}
cancelled() {
  trap - INT TERM
  printf '\n%s\n' "$CANCEL_MSG" >&2
  cleanup
  exit 130
}
trap cleanup EXIT
trap cancelled INT TERM

LANG_CHOICE=id
WARN_WORD=peringatan
C_RESET=""
C_BOLD=""
C_DIM=""
C_CYAN=""
C_GREEN=""
C_YELLOW=""
C_RED=""
C_BANNER=""
E_YELLOW=""
E_RED=""
E_RESET=""
if [ -t 1 ] && [ -z "${NO_COLOR+x}" ]; then
  C_RESET=$(printf '\033[0m')
  C_BOLD=$(printf '\033[1m')
  C_DIM=$(printf '\033[2m')
  C_CYAN=$(printf '\033[36m')
  C_GREEN=$(printf '\033[32m')
  C_YELLOW=$(printf '\033[33m')
  C_RED=$(printf '\033[31m')
  C_BANNER=$(printf '\033[1;36m')
fi
if [ -t 2 ] && [ -z "${NO_COLOR+x}" ]; then
  E_RESET=$(printf '\033[0m')
  E_YELLOW=$(printf '\033[33m')
  E_RED=$(printf '\033[31m')
fi
say() { printf '%s\n' "$*"; }
ok() { printf '%s%s%s\n' "$C_GREEN" "$*" "$C_RESET"; }
note() { printf '%s%s%s\n' "$C_YELLOW" "$*" "$C_RESET"; }
warn() { printf '%s%s: %s%s\n' "$E_YELLOW" "$WARN_WORD" "$*" "$E_RESET" >&2; }
die() { printf '%serror: %s%s\n' "$E_RED" "$*" "$E_RESET" >&2; exit 1; }

printf '%s' "$C_BANNER"
cat <<'EOF'
   ____                  _
  / ___| ___  _ ____   _(_)_  __
 | |  _ / _ \| '__\ \ / / \ \/ /
 | |_| | (_) | |   \ V /| |>  <
  \____|\___/|_|    \_/ |_/_/\_\

  Lightweight, flexible server management panel
EOF
printf '%s' "$C_RESET"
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
  printf '%s%s%s %s[%s]%s: ' "$C_BOLD" "$1" "$C_RESET" "$C_DIM" "$2" "$C_RESET"
  if IFS= read -r reply <&3; then
    if [ -n "$reply" ]; then
      ANSWER=$reply
    fi
  elif [ -n "$reply" ]; then
    ANSWER=$reply
  else
    cancelled
  fi
}

if [ -n "$RAW_LANG" ]; then
  case $RAW_LANG in
    en|id) LANG_CHOICE=$RAW_LANG ;;
    *) die "GORVIX_LANG must be en or id / GORVIX_LANG harus en atau id." ;;
  esac
elif [ "$INTERACTIVE" = "1" ]; then
  while :; do
    say "${C_BOLD}Choose language / Pilih bahasa:${C_RESET}"
    say "  ${C_CYAN}1.${C_RESET} English"
    say "  ${C_CYAN}2.${C_RESET} Bahasa Indonesia ${C_DIM}(default)${C_RESET}"
    printf '%sNumber / Nomor%s %s[2]%s: ' "$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
    if IFS= read -r reply <&3; then
      case $reply in
        ""|2) LANG_CHOICE=id; break ;;
        1) LANG_CHOICE=en; break ;;
        *) note "Type 1 or 2 / Ketik 1 atau 2."; say "" ;;
      esac
    elif [ -n "$reply" ]; then
      case $reply in
        2) LANG_CHOICE=id; break ;;
        1) LANG_CHOICE=en; break ;;
        *) cancelled ;;
      esac
    else
      cancelled
    fi
  done
  say ""
fi

if [ "$LANG_CHOICE" = "en" ]; then
  WARN_WORD=warning
  T_LINUX_ONLY="Gorvix only supports Linux servers."
  T_TARGET_LINUX="Linux without systemd"
  T_TARGET_DETECTED="Detected target"
  T_HOME_UNKNOWN="HOME is unknown; set GORVIX_INSTALL_DIR."
  T_RUNTIME_INVALID="GORVIX_RUNTIME must be docker or process."
  T_DOCKER_TERMUX="Docker cannot run on Android/Termux/proot, using process mode."
  T_RUNTIME_TERMUX="Runtime mode: process (Docker is not available on this target)"
  T_RUNTIME_Q="Server runtime mode:"
  T_RUNTIME_DOCKER="Docker"
  T_RUNTIME_PROCESS="Process"
  T_CHOOSE_NUMBER="Type the number:"
  T_NUMBER_INVALID="Type 1 or 2."
  T_DOCKER_READY="Docker is already installed, using it right away."
  T_INSTALL_DOCKER_Q="Docker is not installed yet, install it too with the official get.docker.com script?"
  T_YES="Yes"
  T_NO="No"
  T_INSTALL_DOCKER_INVALID="GORVIX_INSTALL_DOCKER must be 1 or 0."
  T_DOCKER_SKIPPED="Docker will not be installed, falling back to process mode."
  T_DOCKER_NOT_ROOT="Docker is not installed and the installer is not running as root, falling back to process mode."
  T_PORT_Q="Panel port"
  T_PORT_NUMBER="The port must be a number."
  T_PORT_RANGE="The port must be between 1 and 65535."
  T_PORT_INVALID="Invalid port"
  T_EMAIL_Q="Admin email"
  T_EMAIL_RETRY="That email does not look valid, try again."
  T_EMAIL_INVALID="Invalid admin email"
  T_FOLDER_Q="Install folder"
  T_START_Q="Start Gorvix right after installing?"
  T_NO_START_INVALID="GORVIX_NO_START must be 1 or 0."
  T_SUMMARY="Install summary:"
  T_SUM_TARGET="Target"
  T_SUM_RUNTIME="Runtime"
  T_SUM_DOCKER="Docker"
  T_SUM_DOCKER_INSTALL="installed too via get.docker.com"
  T_SUM_PORT="Port"
  T_SUM_EMAIL="Email"
  T_SUM_FOLDER="Folder"
  T_SUM_START="Start"
  T_SUM_START_NOW="right after installing"
  T_SUM_START_MANUAL="no, start it manually later"
  T_CONFIRM_Q="Continue installing with these choices?"
  T_CANCELLED="Install cancelled."
  T_INSTALLING_DOCKER="Installing Docker via get.docker.com ..."
  T_DOCKER_INSTALLED="Docker is installed and ready to use."
  T_DOCKER_FAILED="Installing Docker failed, falling back to process mode."
  T_CANNOT_CREATE="cannot create"
  T_PASSWORD_FAILED="failed to generate a password; set GORVIX_ADMIN_PASSWORD."
  T_CHECKSUM_MISMATCH="checksum does not match (the download is damaged or tampered with)"
  T_DOWNLOAD="Download"
  T_FROM="from"
  T_CHECKSUM_MISSING="sha256sums.txt is not available in this release; continuing without checksum verification."
  T_BUILD_SOURCE="Building from source"
  T_FRONTEND_FAILED="frontend build failed; the binary uses a placeholder UI (the API still works)."
  T_NPM_MISSING="npm is not available; the binary uses a placeholder UI (the API still works)."
  T_ARCH_NO_BINARY="has no release binary; trying to build from source"
  T_DOWNLOAD_FAILED="downloading the release binary failed; trying to build from source."
  T_BUILD_FAILED="download failed and building from source is not possible (needs Go + git, or check the connection/release version)."
  T_IMAGES_FAILED="egg images were not downloaded; built-in eggs stay empty until the images folder is filled (custom eggs can still be imported)"
  T_SYSTEMD_FAILED="creating/running the systemd service failed; falling back to nohup."
  T_RUNNING_AT="Gorvix is running at"
  T_NOT_RESPONDING="Gorvix is not answering yet at"
  T_CHECK="check"
  T_CHECK_LOG="check the log"
  T_INSTALLED="Gorvix is installed in"
  T_TARGET_WORD="target"
  T_RUNTIME_NOTE="also chosen when creating a server in the panel"
  T_PASSWORD_ONCE="Admin password (shown only this once, keep it safe)"
  T_PASSWORD_SET="Admin password: as set in GORVIX_ADMIN_PASSWORD."
  T_PASSWORD_KEPT="Admin password: unchanged (existing data is reused)."
  T_LINGER="To keep it running after logout"
  T_PROCESS="Process"
  T_PID_AT="pid in"
  T_LOG_AT="log in"
  T_RESTART_MANUAL="Manual restart"
  T_THEN="then"
  T_NOT_STARTED="Not started yet. Run it with"
  T_TERMUX_NOTES="Android/Termux/proot notes:"
  T_TERMUX_NOTE1="systemd is not used here; Gorvix runs via nohup in this session."
  T_TERMUX_NOTE2="Keep the Termux/proot session alive; on Termux run termux-wake-lock"
  T_TERMUX_NOTE3="so Android does not kill the process, and turn off battery optimization"
  T_TERMUX_NOTE4="for Termux."
  T_TERMUX_NOTE5="From another device on the same network"
  T_TERMUX_NOTE6="(for example a Tailscale/LAN IP). Process mode (without Docker) fits here."
  T_CHANGE_PASSWORD="After the first login, change the admin password from account settings."
else
  WARN_WORD=peringatan
  T_LINUX_ONLY="Gorvix cuma mendukung server Linux."
  T_TARGET_LINUX="Linux tanpa systemd"
  T_TARGET_DETECTED="Target terdeteksi"
  T_HOME_UNKNOWN="HOME tidak diketahui; atur GORVIX_INSTALL_DIR."
  T_RUNTIME_INVALID="GORVIX_RUNTIME harus docker atau process."
  T_DOCKER_TERMUX="Docker tidak bisa jalan di Android/Termux/proot, pakai mode proses."
  T_RUNTIME_TERMUX="Mode runtime: proses (Docker tidak tersedia di target ini)"
  T_RUNTIME_Q="Mode runtime server:"
  T_RUNTIME_DOCKER="Docker"
  T_RUNTIME_PROCESS="Proses"
  T_CHOOSE_NUMBER="Ketik nomornya:"
  T_NUMBER_INVALID="Ketik 1 atau 2."
  T_DOCKER_READY="Docker sudah terpasang, langsung dipakai."
  T_INSTALL_DOCKER_Q="Docker belum terpasang, pasang sekalian pakai script resmi get.docker.com?"
  T_YES="Ya"
  T_NO="Tidak"
  T_INSTALL_DOCKER_INVALID="GORVIX_INSTALL_DOCKER harus 1 atau 0."
  T_DOCKER_SKIPPED="Docker tidak dipasang, fallback ke mode proses."
  T_DOCKER_NOT_ROOT="Docker belum terpasang dan installer tidak jalan sebagai root, fallback ke mode proses."
  T_PORT_Q="Port panel"
  T_PORT_NUMBER="Port harus angka ya."
  T_PORT_RANGE="Port harus antara 1 dan 65535 ya."
  T_PORT_INVALID="Port tidak valid"
  T_EMAIL_Q="Email admin"
  T_EMAIL_RETRY="Emailnya kelihatan tidak valid, coba lagi ya."
  T_EMAIL_INVALID="Email admin tidak valid"
  T_FOLDER_Q="Folder install"
  T_START_Q="Langsung jalankan Gorvix setelah install?"
  T_NO_START_INVALID="GORVIX_NO_START harus 1 atau 0."
  T_SUMMARY="Ringkasan install:"
  T_SUM_TARGET="Target"
  T_SUM_RUNTIME="Runtime"
  T_SUM_DOCKER="Docker"
  T_SUM_DOCKER_INSTALL="dipasang sekalian via get.docker.com"
  T_SUM_PORT="Port"
  T_SUM_EMAIL="Email"
  T_SUM_FOLDER="Folder"
  T_SUM_START="Jalan"
  T_SUM_START_NOW="langsung setelah install"
  T_SUM_START_MANUAL="tidak, jalanin manual nanti"
  T_CONFIRM_Q="Lanjut install dengan pilihan ini?"
  T_CANCELLED="Install dibatalkan."
  T_INSTALLING_DOCKER="Memasang Docker via get.docker.com ..."
  T_DOCKER_INSTALLED="Docker terpasang dan siap dipakai."
  T_DOCKER_FAILED="Pasang Docker gagal, fallback ke mode proses."
  T_CANNOT_CREATE="tidak bisa membuat"
  T_PASSWORD_FAILED="gagal generate password; atur GORVIX_ADMIN_PASSWORD."
  T_CHECKSUM_MISMATCH="checksum tidak cocok (download rusak atau dimanipulasi)"
  T_DOWNLOAD="Download"
  T_FROM="dari"
  T_CHECKSUM_MISSING="sha256sums.txt tidak tersedia di rilis ini; lanjut tanpa verifikasi checksum."
  T_BUILD_SOURCE="Build dari source"
  T_FRONTEND_FAILED="build frontend gagal; binary pakai placeholder UI (API tetap jalan)."
  T_NPM_MISSING="npm tidak ada; binary pakai placeholder UI (API tetap jalan)."
  T_ARCH_NO_BINARY="tidak ada binary rilisnya; coba build dari source"
  T_DOWNLOAD_FAILED="download binary rilis gagal; coba build dari source."
  T_BUILD_FAILED="download gagal dan build dari source tidak bisa (butuh Go + git, atau periksa koneksi/versi rilis)."
  T_IMAGES_FAILED="egg images tidak terdownload; egg bawaan kosong sampai folder images diisi (egg custom tetap bisa diimport)"
  T_SYSTEMD_FAILED="systemd service gagal dibuat/dijalankan; fallback nohup."
  T_RUNNING_AT="Gorvix jalan di"
  T_NOT_RESPONDING="Gorvix belum menjawab di"
  T_CHECK="cek"
  T_CHECK_LOG="cek log"
  T_INSTALLED="Gorvix terinstall di"
  T_TARGET_WORD="target"
  T_RUNTIME_NOTE="dipilih juga saat buat server di panel"
  T_PASSWORD_ONCE="Password admin (cuma tampil sekali ini, simpan baik-baik)"
  T_PASSWORD_SET="Password admin: sesuai GORVIX_ADMIN_PASSWORD yang kamu atur."
  T_PASSWORD_KEPT="Password admin: tidak diubah (data lama dipakai lagi)."
  T_LINGER="Biar tetap jalan setelah logout"
  T_PROCESS="Proses"
  T_PID_AT="pid di"
  T_LOG_AT="log di"
  T_RESTART_MANUAL="Restart manual"
  T_THEN="lalu"
  T_NOT_STARTED="Belum dijalankan. Jalanin"
  T_TERMUX_NOTES="Catatan Android/Termux/proot:"
  T_TERMUX_NOTE1="systemd tidak dipakai di sini; Gorvix jalan via nohup di dalam sesi ini."
  T_TERMUX_NOTE2="Jaga sesi Termux/proot tetap hidup; di Termux jalankan termux-wake-lock"
  T_TERMUX_NOTE3="biar Android tidak membunuh prosesnya, dan matikan battery optimization"
  T_TERMUX_NOTE4="buat Termux."
  T_TERMUX_NOTE5="Dari perangkat lain di jaringan yang sama"
  T_TERMUX_NOTE6="(mis. IP Tailscale/LAN). Mode proses (tanpa Docker) yang cocok di sini."
  T_CHANGE_PASSWORD="Setelah login pertama, ganti password admin dari pengaturan akun."
fi

CANCEL_MSG=$T_CANCELLED

ask_choice() {
  choice_default=$4
  ANSWER=$choice_default
  [ "$INTERACTIVE" = "1" ] || return 0
  while :; do
    say "${C_BOLD}$1${C_RESET}"
    say "  ${C_CYAN}1.${C_RESET} $2"
    say "  ${C_CYAN}2.${C_RESET} $3"
    printf '%s%s%s %s[%s]%s: ' "$C_BOLD" "$T_CHOOSE_NUMBER" "$C_RESET" "$C_DIM" "$choice_default" "$C_RESET"
    if IFS= read -r reply <&3; then
      case $reply in
        "") ANSWER=$choice_default; return 0 ;;
        1|2) ANSWER=$reply; return 0 ;;
        *) note "$T_NUMBER_INVALID"; say "" ;;
      esac
    elif [ -n "$reply" ]; then
      case $reply in
        1|2) ANSWER=$reply; return 0 ;;
        *) cancelled ;;
      esac
    else
      cancelled
    fi
  done
}

ask_yes_no() {
  ask_choice "$1" "$T_YES" "$T_NO" "$2"
  if [ "$ANSWER" = "1" ]; then
    ANSWER=1
  else
    ANSWER=0
  fi
}

[ "$(uname -s)" = "Linux" ] || die "$T_LINUX_ONLY"

case $(uname -m) in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l|armv7|armhf) ARCH=armv7 ;;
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
  TARGET_LABEL=$T_TARGET_LINUX
fi
say "${C_DIM}$T_TARGET_DETECTED:${C_RESET} $TARGET ($TARGET_LABEL)"

if [ -n "${GORVIX_INSTALL_DIR:-}" ]; then
  DEFAULT_INSTALL_DIR=$GORVIX_INSTALL_DIR
elif [ "$IS_ROOT" = "1" ] && [ "$TARGET" != "termux" ]; then
  DEFAULT_INSTALL_DIR=/opt/gorvix
elif [ -n "${HOME:-}" ]; then
  DEFAULT_INSTALL_DIR=$HOME/gorvix
else
  die "$T_HOME_UNKNOWN"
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
  *) die "$T_RUNTIME_INVALID" ;;
esac
if [ "$TARGET" = "termux" ]; then
  if [ "$RUNTIME" = "docker" ]; then
    warn "$T_DOCKER_TERMUX"
  fi
  RUNTIME=process
  say "${C_DIM}$T_RUNTIME_TERMUX${C_RESET}"
elif [ -z "$RAW_RUNTIME" ]; then
  if [ "$RUNTIME" = "docker" ]; then
    runtime_default=1
  else
    runtime_default=2
  fi
  ask_choice "$T_RUNTIME_Q" "$T_RUNTIME_DOCKER" "$T_RUNTIME_PROCESS" "$runtime_default"
  if [ "$ANSWER" = "1" ]; then
    RUNTIME=docker
  else
    RUNTIME=process
  fi
fi

INSTALL_DOCKER=0
if [ "$RUNTIME" = "docker" ]; then
  if [ "$HAS_DOCKER" = "1" ]; then
    ok "$T_DOCKER_READY"
  elif [ "$IS_ROOT" = "1" ] && [ "$TARGET" != "termux" ]; then
    case $RAW_INSTALL_DOCKER in
      1) INSTALL_DOCKER=1 ;;
      0) INSTALL_DOCKER=0 ;;
      "")
        ask_yes_no "$T_INSTALL_DOCKER_Q" "1"
        INSTALL_DOCKER=$ANSWER
        ;;
      *) die "$T_INSTALL_DOCKER_INVALID" ;;
    esac
    if [ "$INSTALL_DOCKER" = "0" ]; then
      warn "$T_DOCKER_SKIPPED"
      RUNTIME=process
    fi
  else
    warn "$T_DOCKER_NOT_ROOT"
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
    ask "$T_PORT_Q" "$PORT"
    case $ANSWER in
      ''|*[!0-9]*) note "$T_PORT_NUMBER" ;;
      *)
        if [ "$ANSWER" -ge 1 ] && [ "$ANSWER" -le 65535 ]; then
          PORT=$ANSWER
          break
        fi
        note "$T_PORT_RANGE"
        ;;
    esac
  done
fi
case $PORT in
  ''|*[!0-9]*) die "$T_PORT_INVALID: $PORT" ;;
esac
if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  die "$T_PORT_RANGE"
fi

ADMIN_EMAIL=${RAW_EMAIL:-$(stored_peek GORVIX_ADMIN_EMAIL)}
ADMIN_EMAIL=${ADMIN_EMAIL:-admin@gorvix.local}
if [ -z "$RAW_EMAIL" ]; then
  while :; do
    ask "$T_EMAIL_Q" "$ADMIN_EMAIL"
    case $ANSWER in
      *@*.*) ADMIN_EMAIL=$ANSWER; break ;;
      *) note "$T_EMAIL_RETRY" ;;
    esac
  done
fi
case $ADMIN_EMAIL in
  *@*.*) ;;
  *) die "$T_EMAIL_INVALID: $ADMIN_EMAIL" ;;
esac

INSTALL_DIR=$DEFAULT_INSTALL_DIR
if [ -z "${GORVIX_INSTALL_DIR:-}" ]; then
  ask "$T_FOLDER_Q" "$INSTALL_DIR"
  INSTALL_DIR=$ANSWER
fi

START_NOW=1
case ${GORVIX_NO_START:-} in
  1) START_NOW=0 ;;
  0) START_NOW=1 ;;
  "")
    ask_yes_no "$T_START_Q" "1"
    START_NOW=$ANSWER
    ;;
  *) die "$T_NO_START_INVALID" ;;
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
say "${C_BOLD}$T_SUMMARY${C_RESET}"
say "  ${C_DIM}$T_SUM_TARGET  ${C_RESET}: $TARGET ($TARGET_LABEL)"
say "  ${C_DIM}$T_SUM_RUNTIME ${C_RESET}: $RUNTIME"
if [ "$INSTALL_DOCKER" = "1" ]; then
  say "  ${C_DIM}$T_SUM_DOCKER  ${C_RESET}: $T_SUM_DOCKER_INSTALL"
fi
say "  ${C_DIM}$T_SUM_PORT    ${C_RESET}: $PORT"
say "  ${C_DIM}$T_SUM_EMAIL   ${C_RESET}: $ADMIN_EMAIL"
say "  ${C_DIM}$T_SUM_FOLDER  ${C_RESET}: $INSTALL_DIR"
if [ "$START_NOW" = "1" ]; then
  say "  ${C_DIM}$T_SUM_START   ${C_RESET}: $T_SUM_START_NOW"
else
  say "  ${C_DIM}$T_SUM_START   ${C_RESET}: $T_SUM_START_MANUAL"
fi

if [ "$INTERACTIVE" = "1" ] && [ "$ASSUME_YES" = "0" ]; then
  ask_yes_no "$T_CONFIRM_Q" "1"
  [ "$ANSWER" = "1" ] || die "$T_CANCELLED"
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
  say "$T_INSTALLING_DOCKER"
  DOCKER_SCRIPT=$(mktemp "${TMPDIR:-/tmp}/gorvix-docker.XXXXXX") || return 1
  if ! fetch "https://get.docker.com" "$DOCKER_SCRIPT"; then
    rm -f "$DOCKER_SCRIPT"
    return 1
  fi
  if sh "$DOCKER_SCRIPT" </dev/null; then
    rm -f "$DOCKER_SCRIPT"
  else
    rm -f "$DOCKER_SCRIPT"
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
    ok "$T_DOCKER_INSTALLED"
  else
    warn "$T_DOCKER_FAILED"
    RUNTIME=process
  fi
fi

mkdir -p "$INSTALL_DIR/data" || die "$T_CANNOT_CREATE $INSTALL_DIR"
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
  [ -n "$ADMIN_PASSWORD" ] || die "$T_PASSWORD_FAILED"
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
  [ "$actual" = "$expected" ] || die "checksum $2 $T_CHECKSUM_MISMATCH."
}

download_release() {
  [ -n "$ARCH" ] || return 1
  base=$(release_base)
  asset="gorvix-linux-$ARCH"
  say "$T_DOWNLOAD $asset ($VERSION) $T_FROM github.com/$REPO ..."
  fetch "$base/$asset" "$INSTALL_DIR/.gorvix.new" || return 1
  [ -s "$INSTALL_DIR/.gorvix.new" ] || return 1
  if fetch "$base/sha256sums.txt" "$INSTALL_DIR/.sha256sums.txt"; then
    verify_checksum "$INSTALL_DIR/.gorvix.new" "$asset" "$INSTALL_DIR/.sha256sums.txt"
    rm -f "$INSTALL_DIR/.sha256sums.txt"
  else
    warn "$T_CHECKSUM_MISSING"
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
  say "$T_BUILD_SOURCE (github.com/$REPO) ..."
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
      warn "$T_FRONTEND_FAILED"
    fi
  else
    warn "$T_NPM_MISSING"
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
    warn "arch $(uname -m) $T_ARCH_NO_BINARY."
  else
    warn "$T_DOWNLOAD_FAILED"
  fi
  build_from_source || die "$T_BUILD_FAILED"
fi
download_images || warn "$T_IMAGES_FAILED: $INSTALL_DIR/images."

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
    warn "$T_SYSTEMD_FAILED"
    start_nohup
    MODE=nohup
  fi
else
  start_nohup
  MODE=nohup
fi

if [ "$MODE" != "none" ]; then
  if wait_healthy; then
    ok "$T_RUNNING_AT http://localhost:$PORT"
  else
    warn "$T_NOT_RESPONDING http://$HOST:$PORT/api/health."
    if [ "$MODE" = "systemd" ]; then
      warn "$T_CHECK: $SYSTEMD_CMD status gorvix; journalctl -u gorvix -n 50"
    else
      warn "$T_CHECK_LOG: tail -n 50 $INSTALL_DIR/gorvix.log"
    fi
    exit 1
  fi
fi

say ""
ok "$T_INSTALLED $INSTALL_DIR ($T_TARGET_WORD: $TARGET)"
say "  ${C_DIM}URL     ${C_RESET}: http://localhost:$PORT"
say "  ${C_DIM}Email   ${C_RESET}: $ADMIN_EMAIL"
say "  ${C_DIM}Runtime ${C_RESET}: $RUNTIME ($T_RUNTIME_NOTE)"
if [ -n "$GENERATED_PASSWORD" ]; then
  say "  ${C_DIM}$T_PASSWORD_ONCE:${C_RESET} $GENERATED_PASSWORD"
elif [ "$FIRST_INSTALL" = "1" ] && [ -n "$RAW_PASSWORD" ]; then
  say "  $T_PASSWORD_SET"
elif [ "$FIRST_INSTALL" = "0" ]; then
  say "  $T_PASSWORD_KEPT"
fi
case $MODE in
  systemd)
    say "  Service: $SYSTEMD_CMD status|restart|stop gorvix"
    if [ "$IS_ROOT" = "0" ]; then
      say "  $T_LINGER: loginctl enable-linger ${USER:-$(id -un)}"
    fi
    ;;
  nohup)
    say "  $T_PROCESS: nohup, $T_PID_AT $INSTALL_DIR/gorvix.pid, $T_LOG_AT $INSTALL_DIR/gorvix.log"
    say "  $T_RESTART_MANUAL: kill \$(cat $INSTALL_DIR/gorvix.pid), $T_THEN $INSTALL_DIR/run.sh"
    ;;
  none)
    say "  $T_NOT_STARTED: $INSTALL_DIR/run.sh"
    ;;
esac
if [ "$TARGET" = "termux" ]; then
  say ""
  say "${C_BOLD}$T_TERMUX_NOTES${C_RESET}"
  say "  - $T_TERMUX_NOTE1"
  say "  - $T_TERMUX_NOTE2"
  say "    $T_TERMUX_NOTE3"
  say "    $T_TERMUX_NOTE4"
  say "  - $T_TERMUX_NOTE5: http://<IP>:$PORT"
  say "    $T_TERMUX_NOTE6"
fi
say ""
say "$T_CHANGE_PASSWORD"

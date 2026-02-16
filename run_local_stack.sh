#!/usr/bin/env bash
set -euo pipefail

# Starts/stops the local GodsWar stack:
#   - auth server (local DB + server list)
#   - game server (local session validation + startup replay)
#   - proxy (client-facing ports + auth/game forwarding)
#
# Usage:
#   ./run_local_stack.sh start
#   ./run_local_stack.sh stop
#   ./run_local_stack.sh restart
#   ./run_local_stack.sh status
#   ./run_local_stack.sh logs [auth|game|proxy|all]
#
# Optional env overrides:
#   SERVERS='1:Origin,2:Olympus,3:Tartarus'
#   REMOTE_HOST='127.0.0.1'
#   AUTH_LISTEN='0.0.0.0' AUTH_PORT='15999'
#   AUTH_GAME_HOST='127.1.1.110' AUTH_GAME_PORT='23333'
#   GAME_LISTEN='0.0.0.0' GAME_PORT='31333'
#   GAME_STARTUP_CAPTURE='/path/to/session.gwpk'
#   GAME_ALLOW_EMPTY_STARTUP='0' (set 1 to allow startup replay disabled)
#   GAME_NO_CHAR_FACTION='0' GAME_IDLE_TIMEOUT_SEC='300'
#   PROXY_LISTEN='0.0.0.0' PROXY_AUTH_PORT='6999' PROXY_LOGIN_PORT='7333' PROXY_GAME_PORT='23333'
#   PROXY_LOGIN_REMOTE='host:port' (default: 127.0.0.1:31334 to avoid remote fallback)
#   ALLOW_GWORIGINSV='1' to skip gworiginsv.exe safety check

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AUTH_DIR="${ROOT_DIR}/auth"
GAME_DIR="${ROOT_DIR}/game-server"
PROXY_DIR="${ROOT_DIR}/proxy"

RUN_DIR="${ROOT_DIR}/.run"
PID_DIR="${RUN_DIR}/pids"
LOG_ROOT="${ROOT_DIR}/logs"
GO_CACHE_DIR="${GO_CACHE_DIR:-${ROOT_DIR}/.cache/go-build}"
GO_MOD_CACHE_DIR="${GO_MOD_CACHE_DIR:-${ROOT_DIR}/.cache/go-mod}"
GO_WORK_FILE="${GO_WORK_FILE:-${ROOT_DIR}/go.work}"
SKIP_BUILD="${SKIP_BUILD:-0}"

SERVERS="${SERVERS:-1:Origin}"
# Local-only default to avoid accidental remote fallback.
# You can still override REMOTE_HOST / PROXY_LOGIN_REMOTE explicitly.
REMOTE_HOST="${REMOTE_HOST:-127.0.0.1}"

AUTH_LISTEN="${AUTH_LISTEN:-0.0.0.0}"
AUTH_PORT="${AUTH_PORT:-15999}"
AUTH_DB="${AUTH_DB:-${AUTH_DIR}/godswar.db}"
AUTH_GAME_HOST="${AUTH_GAME_HOST:-127.1.1.110}"
AUTH_GAME_PORT="${AUTH_GAME_PORT:-23333}"

GAME_LISTEN="${GAME_LISTEN:-0.0.0.0}"
GAME_PORT="${GAME_PORT:-31333}"
GAME_DB="${GAME_DB:-${AUTH_DB}}"
DEFAULT_STARTUP_CAPTURE="${ROOT_DIR}/captures/baseline_20260216/capture_20260216_115942.gwpk"
LEGACY_STARTUP_CAPTURE="${ROOT_DIR}/captures/session1.gwpk"
if [[ -z "${GAME_STARTUP_CAPTURE:-}" ]]; then
  if [[ -f "${DEFAULT_STARTUP_CAPTURE}" ]]; then
    GAME_STARTUP_CAPTURE="${DEFAULT_STARTUP_CAPTURE}"
  else
    GAME_STARTUP_CAPTURE="${LEGACY_STARTUP_CAPTURE}"
  fi
fi
GAME_ALLOW_EMPTY_STARTUP="${GAME_ALLOW_EMPTY_STARTUP:-0}"
GAME_NO_CHAR_FACTION="${GAME_NO_CHAR_FACTION:-0}"
GAME_IDLE_TIMEOUT_SEC="${GAME_IDLE_TIMEOUT_SEC:-300}"

PROXY_LISTEN="${PROXY_LISTEN:-0.0.0.0}"
PROXY_AUTH_PORT="${PROXY_AUTH_PORT:-6999}"
PROXY_LOGIN_PORT="${PROXY_LOGIN_PORT:-7333}"
PROXY_GAME_PORT="${PROXY_GAME_PORT:-23333}"
PROXY_AUTH_REMOTE="${PROXY_AUTH_REMOTE:-127.0.0.1:${AUTH_PORT}}"
PROXY_GAME_REMOTE="${PROXY_GAME_REMOTE:-127.0.0.1:${GAME_PORT}}"
# Login server is not implemented locally yet. Route LOGIN to a local unused port
# by default so it cannot silently hit remote infra.
PROXY_LOGIN_REMOTE="${PROXY_LOGIN_REMOTE:-127.0.0.1:31334}"
ALLOW_GWORIGINSV="${ALLOW_GWORIGINSV:-0}"
ALLOW_REMOTE="${ALLOW_REMOTE:-0}"

usage() {
  cat <<'EOF'
Usage:
  run_local_stack.sh start
  run_local_stack.sh stop
  run_local_stack.sh restart
  run_local_stack.sh status
  run_local_stack.sh logs [auth|game|proxy|all]
EOF
}

ensure_dirs() {
  mkdir -p "${PID_DIR}" "${LOG_ROOT}" "${GO_CACHE_DIR}" "${GO_MOD_CACHE_DIR}"
}

check_conflicts() {
  # If original proxy is running, the client can bypass this local stack and hit remote.
  if [[ "${ALLOW_GWORIGINSV}" != "1" ]] && pgrep -f '[g]woriginsv\.exe' >/dev/null 2>&1; then
    echo "gworiginsv.exe is running; stop it before starting local stack." >&2
    echo "Set ALLOW_GWORIGINSV=1 to bypass this safety check." >&2
    exit 1
  fi

  if [[ "${ALLOW_REMOTE}" != "1" ]]; then
    for hp in "${PROXY_AUTH_REMOTE}" "${PROXY_LOGIN_REMOTE}" "${PROXY_GAME_REMOTE}"; do
      local host="${hp%:*}"
      host="${host#[}"
      host="${host%]}"
      case "${host}" in
        ""|"localhost"|"127.0.0.1"|"0.0.0.0"|"::1"|127.*)
          ;;
        *)
          echo "Refusing non-local backend '${hp}' (ALLOW_REMOTE=0)." >&2
          echo "Set ALLOW_REMOTE=1 only if you intentionally want remote routing." >&2
          exit 1
          ;;
      esac
    done
  fi
}

pid_file() {
  local name="$1"
  printf '%s/%s.pid' "${PID_DIR}" "${name}"
}

read_pid() {
  local name="$1"
  local file
  file="$(pid_file "${name}")"
  if [[ -f "${file}" ]]; then
    cat "${file}"
    return 0
  fi
  return 1
}

is_pid_running() {
  local pid="$1"
  kill -0 "${pid}" 2>/dev/null
}

is_running() {
  local name="$1"
  local pid
  pid="$(read_pid "${name}" 2>/dev/null || true)"
  if [[ -n "${pid}" ]] && is_pid_running "${pid}"; then
    return 0
  fi
  return 1
}

store_pid() {
  local name="$1"
  local pid="$2"
  printf '%s\n' "${pid}" >"$(pid_file "${name}")"
}

remove_pid() {
  local name="$1"
  rm -f "$(pid_file "${name}")"
}

build_binaries() {
  (
    cd "${AUTH_DIR}"
    GOWORK="${GO_WORK_FILE}" GOCACHE="${GO_CACHE_DIR}" GOMODCACHE="${GO_MOD_CACHE_DIR}" go build -o godswar-auth .
  )
  (
    cd "${GAME_DIR}"
    GOWORK="${GO_WORK_FILE}" GOCACHE="${GO_CACHE_DIR}" GOMODCACHE="${GO_MOD_CACHE_DIR}" go build -o godswar-game .
  )
  (
    cd "${PROXY_DIR}"
    GOWORK="${GO_WORK_FILE}" GOCACHE="${GO_CACHE_DIR}" GOMODCACHE="${GO_MOD_CACHE_DIR}" go build -o godswar-proxy .
  )
}

ensure_executable() {
  local path="$1"
  if [[ ! -x "${path}" ]]; then
    echo "Missing executable: ${path}" >&2
    echo "Run with SKIP_BUILD=0 (default) or build binaries manually first." >&2
    exit 1
  fi
}

start_process() {
  local name="$1"
  local logfile="$2"
  shift 2

  "$@" >"${logfile}" 2>&1 &
  local pid=$!
  store_pid "${name}" "${pid}"

  sleep 0.25
  if ! is_pid_running "${pid}"; then
    remove_pid "${name}"
    echo "Failed to start ${name}. Last log lines:" >&2
    tail -n 50 "${logfile}" >&2 || true
    return 1
  fi
}

stop_process() {
  local name="$1"
  local pid
  pid="$(read_pid "${name}" 2>/dev/null || true)"
  if [[ -z "${pid}" ]]; then
    return 0
  fi

  if is_pid_running "${pid}"; then
    kill -TERM "${pid}" 2>/dev/null || true
    for _ in $(seq 1 40); do
      if ! is_pid_running "${pid}"; then
        break
      fi
      sleep 0.1
    done
    if is_pid_running "${pid}"; then
      kill -KILL "${pid}" 2>/dev/null || true
    fi
  fi
  remove_pid "${name}"
}

start_stack() {
  ensure_dirs
  check_conflicts

  if is_running auth || is_running game || is_running proxy; then
    echo "Stack already running. Use: $0 restart"
    exit 1
  fi

  if [[ "${SKIP_BUILD}" == "1" ]]; then
    echo "Skipping build (SKIP_BUILD=1)."
  else
    build_binaries
  fi

  ensure_executable "${AUTH_DIR}/godswar-auth"
  ensure_executable "${GAME_DIR}/godswar-game"
  ensure_executable "${PROXY_DIR}/godswar-proxy"

  if [[ ! -f "${GAME_STARTUP_CAPTURE}" ]]; then
    if [[ "${GAME_ALLOW_EMPTY_STARTUP}" == "1" ]]; then
      echo "Warning: startup capture not found: ${GAME_STARTUP_CAPTURE}" >&2
      echo "         continuing with startup replay disabled (may break character load)." >&2
    else
      echo "Missing startup capture: ${GAME_STARTUP_CAPTURE}" >&2
      echo "Set GAME_STARTUP_CAPTURE to a valid .gwpk or GAME_ALLOW_EMPTY_STARTUP=1 to bypass." >&2
      exit 1
    fi
  fi

  local run_id
  run_id="$(date +%Y%m%d_%H%M%S)"
  local run_log_dir="${LOG_ROOT}/${run_id}"
  mkdir -p "${run_log_dir}"
  ln -sfn "${run_log_dir}" "${LOG_ROOT}/latest"
  printf '%s\n' "${run_log_dir}" >"${RUN_DIR}/current_log_dir"

  local auth_log="${run_log_dir}/auth.log"
  local game_log="${run_log_dir}/game.log"
  local proxy_log="${run_log_dir}/proxy.log"
  local capture_file="${run_log_dir}/proxy_capture.gwpk"

  local game_args=(
    "${GAME_DIR}/godswar-game"
    -listen "${GAME_LISTEN}"
    -port "${GAME_PORT}"
    -db "${GAME_DB}"
    -no-char-faction "${GAME_NO_CHAR_FACTION}"
    -idle-timeout-sec "${GAME_IDLE_TIMEOUT_SEC}"
  )
  if [[ -f "${GAME_STARTUP_CAPTURE}" ]]; then
    game_args+=(-startup-capture "${GAME_STARTUP_CAPTURE}")
  fi

  local proxy_args=(
    "${PROXY_DIR}/godswar-proxy"
    -listen "${PROXY_LISTEN}"
    -remote "${REMOTE_HOST}"
    -auth-port "${PROXY_AUTH_PORT}"
    -login-port "${PROXY_LOGIN_PORT}"
    -game-port "${PROXY_GAME_PORT}"
    -auth-remote "${PROXY_AUTH_REMOTE}"
    -game-remote "${PROXY_GAME_REMOTE}"
    -capture "${capture_file}"
  )
  if [[ -n "${PROXY_LOGIN_REMOTE}" ]]; then
    proxy_args+=(-login-remote "${PROXY_LOGIN_REMOTE}")
  fi

  start_process auth "${auth_log}" \
    "${AUTH_DIR}/godswar-auth" \
    -listen "${AUTH_LISTEN}" \
    -port "${AUTH_PORT}" \
    -db "${AUTH_DB}" \
    -game-host "${AUTH_GAME_HOST}" \
    -game-port "${AUTH_GAME_PORT}" \
    -servers "${SERVERS}" || {
      stop_process proxy
      stop_process game
      stop_process auth
      exit 1
    }

  start_process game "${game_log}" "${game_args[@]}" || {
    stop_process proxy
    stop_process game
    stop_process auth
    exit 1
  }

  start_process proxy "${proxy_log}" "${proxy_args[@]}" || {
    stop_process proxy
    stop_process game
    stop_process auth
    exit 1
  }

  echo "Stack started."
  echo "  Auth : ${AUTH_LISTEN}:${AUTH_PORT} -> DB ${AUTH_DB}"
  echo "  Game : ${GAME_LISTEN}:${GAME_PORT} (proxy forwards ${PROXY_GAME_PORT} -> ${PROXY_GAME_REMOTE})"
  echo "         mode=auto-char-routing no-char-faction=${GAME_NO_CHAR_FACTION} idle-timeout-sec=${GAME_IDLE_TIMEOUT_SEC}"
  echo "         startup-capture=${GAME_STARTUP_CAPTURE}"
  echo "  Proxy: ${PROXY_LISTEN}:${PROXY_AUTH_PORT},${PROXY_LOGIN_PORT},${PROXY_GAME_PORT}"
  echo "         AUTH->${PROXY_AUTH_REMOTE} LOGIN->${PROXY_LOGIN_REMOTE} GAME->${PROXY_GAME_REMOTE}"
  echo "Logs:"
  echo "  ${auth_log}"
  echo "  ${game_log}"
  echo "  ${proxy_log}"
  echo "Capture:"
  echo "  ${capture_file}"
  echo "Tip: tail -f ${LOG_ROOT}/latest/*.log"
}

stop_stack() {
  ensure_dirs
  stop_process proxy
  stop_process game
  stop_process auth
  echo "Stack stopped."
}

status_stack() {
  ensure_dirs
  for name in auth game proxy; do
    if is_running "${name}"; then
      echo "${name}: running (pid $(read_pid "${name}"))"
    else
      echo "${name}: stopped"
    fi
  done

  if [[ -L "${LOG_ROOT}/latest" ]]; then
    local latest
    latest="$(readlink "${LOG_ROOT}/latest")"
    echo "latest logs: ${latest}"
  fi
}

logs_stack() {
  ensure_dirs
  local which="${1:-all}"
  local latest_dir

  if [[ ! -L "${LOG_ROOT}/latest" ]]; then
    echo "No logs found. Start the stack first."
    exit 1
  fi

  latest_dir="$(readlink -f "${LOG_ROOT}/latest")"
  case "${which}" in
    auth)
      exec tail -f "${latest_dir}/auth.log"
      ;;
    game)
      exec tail -f "${latest_dir}/game.log"
      ;;
    proxy)
      exec tail -f "${latest_dir}/proxy.log"
      ;;
    all)
      exec tail -f "${latest_dir}/auth.log" "${latest_dir}/game.log" "${latest_dir}/proxy.log"
      ;;
    *)
      echo "Unknown logs target: ${which}" >&2
      usage
      exit 1
      ;;
  esac
}

cmd="${1:-start}"
case "${cmd}" in
  start)
    start_stack
    ;;
  stop)
    stop_stack
    ;;
  restart)
    stop_stack
    start_stack
    ;;
  status)
    status_stack
    ;;
  logs)
    logs_stack "${2:-all}"
    ;;
  *)
    usage
    exit 1
    ;;
esac

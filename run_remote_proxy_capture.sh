#!/usr/bin/env bash
set -euo pipefail

# Runs only godswar-proxy against the remote backend to capture live traffic.
#
# Usage:
#   ./run_remote_proxy_capture.sh start
#   ./run_remote_proxy_capture.sh stop
#   ./run_remote_proxy_capture.sh restart
#   ./run_remote_proxy_capture.sh status
#   ./run_remote_proxy_capture.sh logs
#
# Optional env overrides:
#   REMOTE_HOST='gnet.sush1.xyz'
#   PROXY_LISTEN='0.0.0.0'
#   PROXY_AUTH_PORT='5999'
#   PROXY_LOGIN_PORT='1333'
#   PROXY_GAME_PORT='13333'
#   SKIP_BUILD='0'
#   GO_CACHE_DIR='/path'
#   GO_MOD_CACHE_DIR='/path'

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROXY_DIR="${ROOT_DIR}/proxy"
RUN_DIR="${ROOT_DIR}/.run"
PID_DIR="${RUN_DIR}/pids"
LOG_ROOT="${ROOT_DIR}/logs/remote_proxy"
GO_CACHE_DIR="${GO_CACHE_DIR:-${ROOT_DIR}/.cache/go-build}"
GO_MOD_CACHE_DIR="${GO_MOD_CACHE_DIR:-$(go env GOMODCACHE)}"
GO_WORK_FILE="${GO_WORK_FILE:-${ROOT_DIR}/go.work}"
SKIP_BUILD="${SKIP_BUILD:-0}"

REMOTE_HOST="${REMOTE_HOST:-gnet.sush1.xyz}"
PROXY_LISTEN="${PROXY_LISTEN:-0.0.0.0}"
PROXY_AUTH_PORT="${PROXY_AUTH_PORT:-5999}"
PROXY_LOGIN_PORT="${PROXY_LOGIN_PORT:-1333}"
PROXY_GAME_PORT="${PROXY_GAME_PORT:-13333}"

PID_FILE="${PID_DIR}/remote_proxy.pid"
LATEST_LOG_LINK="${LOG_ROOT}/latest.log"
LATEST_GWPK_LINK="${LOG_ROOT}/latest.gwpk"
LATEST_GWRAW_LINK="${LOG_ROOT}/latest.gwraw"

usage() {
  cat <<'USAGE'
Usage:
  run_remote_proxy_capture.sh start
  run_remote_proxy_capture.sh stop
  run_remote_proxy_capture.sh restart
  run_remote_proxy_capture.sh status
  run_remote_proxy_capture.sh logs
USAGE
}

ensure_dirs() {
  mkdir -p "${PID_DIR}" "${LOG_ROOT}" "${GO_CACHE_DIR}"
}

read_pid() {
  if [[ -f "${PID_FILE}" ]]; then
    cat "${PID_FILE}"
    return 0
  fi
  return 1
}

is_pid_running() {
  local pid="$1"
  kill -0 "${pid}" 2>/dev/null
}

is_running() {
  local pid
  pid="$(read_pid 2>/dev/null || true)"
  [[ -n "${pid}" ]] && is_pid_running "${pid}"
}

store_pid() {
  local pid="$1"
  printf '%s\n' "${pid}" >"${PID_FILE}"
}

remove_pid() {
  rm -f "${PID_FILE}"
}

check_port_free() {
  local port="$1"
  if lsof -nP -iTCP:"${port}" -sTCP:LISTEN >/dev/null 2>&1; then
    echo "Port ${port} is already in use. Stop local stack/proxy first." >&2
    lsof -nP -iTCP:"${port}" -sTCP:LISTEN >&2 || true
    exit 1
  fi
}

build_proxy() {
  (
    cd "${PROXY_DIR}"
    GOWORK="${GO_WORK_FILE}" GOCACHE="${GO_CACHE_DIR}" GOMODCACHE="${GO_MOD_CACHE_DIR}" go build -o godswar-proxy .
  )
}

ensure_proxy_executable() {
  local exe="${PROXY_DIR}/godswar-proxy"
  if [[ ! -x "${exe}" ]]; then
    echo "Missing executable: ${exe}" >&2
    echo "Run start with SKIP_BUILD=0 (default) or build proxy manually first." >&2
    exit 1
  fi
}

start_capture() {
  ensure_dirs

  if is_running; then
    echo "Remote capture proxy already running (pid $(read_pid))." >&2
    echo "Use: $0 restart"
    exit 1
  fi

  check_port_free "${PROXY_AUTH_PORT}"
  check_port_free "${PROXY_LOGIN_PORT}"
  check_port_free "${PROXY_GAME_PORT}"

  if [[ "${SKIP_BUILD}" == "1" ]]; then
    echo "Skipping proxy build (SKIP_BUILD=1)."
  else
    build_proxy
  fi

  ensure_proxy_executable

  local run_id
  run_id="$(date +%Y%m%d_%H%M%S)"
  local log_file="${LOG_ROOT}/proxy_${run_id}.log"
  local capture_file="${LOG_ROOT}/capture_${run_id}.gwpk"
  local raw_capture_file="${LOG_ROOT}/raw_${run_id}.gwraw"

  "${PROXY_DIR}/godswar-proxy" \
    -listen "${PROXY_LISTEN}" \
    -remote "${REMOTE_HOST}" \
    -auth-port "${PROXY_AUTH_PORT}" \
    -login-port "${PROXY_LOGIN_PORT}" \
    -game-port "${PROXY_GAME_PORT}" \
    -capture "${capture_file}" \
    -raw-capture "${raw_capture_file}" \
    >"${log_file}" 2>&1 &

  local pid=$!
  store_pid "${pid}"

  sleep 0.4
  if ! is_pid_running "${pid}"; then
    remove_pid
    echo "Failed to start remote capture proxy. Last log lines:" >&2
    tail -n 80 "${log_file}" >&2 || true
    exit 1
  fi

  ln -sfn "${log_file}" "${LATEST_LOG_LINK}"
  ln -sfn "${capture_file}" "${LATEST_GWPK_LINK}"
  ln -sfn "${raw_capture_file}" "${LATEST_GWRAW_LINK}"

  echo "Remote capture proxy started."
  echo "  PID:      ${pid}"
  echo "  Listen:   ${PROXY_LISTEN}:${PROXY_AUTH_PORT},${PROXY_LOGIN_PORT},${PROXY_GAME_PORT}"
  echo "  Remote:   ${REMOTE_HOST}:${PROXY_AUTH_PORT},${PROXY_LOGIN_PORT},${PROXY_GAME_PORT}"
  echo "  Log:      ${log_file}"
  echo "  Capture:  ${capture_file}"
  echo "  Raw:      ${raw_capture_file}"
  echo "Tip: tail -f ${LATEST_LOG_LINK}"
}

stop_capture() {
  ensure_dirs
  local pid
  pid="$(read_pid 2>/dev/null || true)"

  if [[ -z "${pid}" ]]; then
    echo "Remote capture proxy already stopped."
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

  remove_pid
  echo "Remote capture proxy stopped."
}

status_capture() {
  ensure_dirs
  if is_running; then
    echo "remote-proxy: running (pid $(read_pid))"
  else
    echo "remote-proxy: stopped"
  fi

  if [[ -L "${LATEST_LOG_LINK}" ]]; then
    echo "latest log: $(readlink -f "${LATEST_LOG_LINK}")"
  fi
  if [[ -L "${LATEST_GWPK_LINK}" ]]; then
    echo "latest capture: $(readlink -f "${LATEST_GWPK_LINK}")"
  fi
  if [[ -L "${LATEST_GWRAW_LINK}" ]]; then
    echo "latest raw capture: $(readlink -f "${LATEST_GWRAW_LINK}")"
  fi
}

logs_capture() {
  ensure_dirs
  if [[ ! -L "${LATEST_LOG_LINK}" ]]; then
    echo "No capture log found. Start first." >&2
    exit 1
  fi
  tail -f "${LATEST_LOG_LINK}"
}

cmd="${1:-}"
case "${cmd}" in
  start)
    start_capture
    ;;
  stop)
    stop_capture
    ;;
  restart)
    stop_capture
    start_capture
    ;;
  status)
    status_capture
    ;;
  logs)
    logs_capture
    ;;
  *)
    usage
    exit 1
    ;;
esac

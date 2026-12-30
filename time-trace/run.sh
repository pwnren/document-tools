#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
app="TimeTrace"
binary="timetrace"
url="http://127.0.0.1:8790"
expected="timetrace-ready"
if [[ ! -x "$binary" ]] || find . -maxdepth 2 -type f \( -name '*.go' -o -name '*.py' -o -name '*.html' -o -name '*.js' -o -name '*.css' -o -name go.mod \) -newer "$binary" -print -quit | grep -q .; then
  go build -trimpath -o "$binary" .
fi
if [[ -x .venv/bin/python ]]; then export TIMETRACE_PYTHON="$(pwd)/.venv/bin/python"; fi
if [[ ${1:-} == "--no-browser" ]]; then shift; exec "./$binary" "$@"; fi
if [[ $# -gt 0 ]]; then echo "Use ./run.sh --no-browser for custom binary flags, or ./$binary -help." >&2; exit 2; fi
if ! command -v curl >/dev/null; then echo "Install curl (sudo apt-get install curl) before launching." >&2; exit 1; fi
ready(){ [[ "$(curl --noproxy '*' -fsS --connect-timeout 1 --max-time 2 "$url/healthz" 2>/dev/null || true)" == "$expected" ]]; }
open_browser(){
  if (( EUID == 0 )); then echo "Open $url manually. Run the launcher as your regular desktop user, not sudo." >&2; return 1; fi
  if [[ -z ${DISPLAY:-} && -z ${WAYLAND_DISPLAY:-} ]]; then echo "No desktop display detected. Open $url in your local browser." >&2; return 1; fi
  local log_dir="${XDG_STATE_HOME:-$HOME/.local/state}/timetrace"
  local log_file
  if mkdir -p "$log_dir" && : > "$log_dir/browser.log"; then log_file="$log_dir/browser.log"; else log_file=$(mktemp -t timetrace-browser.XXXXXX); fi
  try_browser(){
    local cmd="$1"; shift
    command -v "$cmd" >/dev/null 2>&1 || return 1
    echo "Opening $url with $cmd..."
    printf '\n--- %s ---\n' "$cmd" >>"$log_file"
    if command -v setsid >/dev/null 2>&1; then setsid --wait "$cmd" "$@" "$url" >>"$log_file" 2>&1 & else "$cmd" "$@" "$url" >>"$log_file" 2>&1 & fi
    local pid=$!
    sleep 1
    if kill -0 "$pid" 2>/dev/null; then echo "Browser started. If no tab appears, check $log_file"; return 0; fi
    if wait "$pid"; then echo "Browser command accepted.";return 0; fi
    echo "$cmd failed; trying another browser. See $log_file" >&2;return 1
  }
  if [[ -n ${TIMETRACE_BROWSER:-} ]]; then
    case "${TIMETRACE_BROWSER##*/}" in google-chrome|google-chrome-stable|chromium|chromium-browser|firefox|firefox-esr|brave-browser|microsoft-edge) try_browser "$TIMETRACE_BROWSER" --new-tab && return 0;; *) try_browser "$TIMETRACE_BROWSER" && return 0;; esac
  fi
  try_browser google-chrome --new-tab || try_browser google-chrome-stable --new-tab || try_browser chromium --new-tab || try_browser chromium-browser --new-tab || try_browser firefox --new-tab || try_browser firefox-esr --new-tab || try_browser brave-browser --new-tab || try_browser microsoft-edge --new-tab || try_browser xdg-open || { echo "Could not open browser. Open $url manually. Log: $log_file" >&2;return 1; }
}
if ready; then echo "$app is already running at $url";open_browser || true;exit 0;fi
"./$binary" &
server_pid=$!
cleanup(){ if kill -0 "$server_pid" 2>/dev/null; then kill "$server_pid" 2>/dev/null || true;wait "$server_pid" 2>/dev/null || true;fi; }
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for ((i=0;i<60;i++)); do
  if ! kill -0 "$server_pid" 2>/dev/null; then echo "$app stopped before it became ready. Check the error above." >&2; if wait "$server_pid";then exit 1;else exit $?;fi;fi
  if ready; then echo "$app HTTP server is ready: $url";open_browser || true;echo "Keep this terminal open. Ctrl+C stops $app.";wait "$server_pid";exit $?;fi
  sleep .25
done
echo "Timed out waiting for $url" >&2
exit 1

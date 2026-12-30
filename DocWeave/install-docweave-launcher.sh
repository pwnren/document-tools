#!/usr/bin/env bash
# Install a per-user Debian desktop/menu launcher and start DocWeave now.
set -euo pipefail

if (( EUID == 0 )); then
    echo "Run this script as your normal desktop user, without sudo." >&2
    exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
if [[ $# -gt 0 ]]; then
    project="$(cd -- "$1" && pwd -P)"
elif [[ -f "$script_dir/run.sh" && -f "$script_dir/main.go" ]]; then
    project="$script_dir"
else
    project="$(pwd -P)"
fi

if [[ ! -f "$project/run.sh" || ! -f "$project/main.go" ]] ||
   ! grep -q 'DocWeave' "$project/main.go"; then
    echo "Place this installer in the extracted DocWeave folder next to run.sh," >&2
    echo "or pass the full path to that folder as the first argument." >&2
    exit 1
fi
command -v python3 >/dev/null || { echo "Run install-debian.sh first." >&2; exit 1; }
command -v flock >/dev/null || { echo "Required command: flock (util-linux)." >&2; exit 1; }

bin_dir="$HOME/.local/bin"
app_dir="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
launcher="$bin_dir/docweave-launch"
entry="$app_dir/docweave.desktop"
mkdir -p "$bin_dir" "$app_dir"

# Store the actual project directory with shell-safe quoting.
{
    printf '#!/usr/bin/env bash\n'
    printf 'project=%q\n' "$project"
    cat <<'LAUNCH'
set -euo pipefail
url="http://127.0.0.1:8765/"
state="${XDG_STATE_HOME:-$HOME/.local/state}/docweave"
mkdir -p "$state"
log="$state/server.log"

fail() {
    local msg="$1"
    printf '%s\nLog: %s\n' "$msg" "$log" >&2
    if command -v notify-send >/dev/null && [[ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]]; then
        notify-send -u critical "DocWeave" "$msg" || true
    fi
    exit 1
}

ready() {
    python3 - <<'PY' >/dev/null 2>&1
import urllib.request
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
with opener.open("http://127.0.0.1:8765/", timeout=1) as response:
    data = response.read(32768)
    if b"<title>DocWeave" not in data:
        raise SystemExit(1)
PY
}

[[ -f "$project/run.sh" ]] || fail "DocWeave's folder moved. Run the installer again."
# Prevent simultaneous clicks from starting duplicate servers.
exec 9>"$state/launch.lock"
flock -w 120 9 || fail "Another DocWeave launch is taking too long."
if ! ready; then
    cd "$project"
    # Do not let the server inherit the launcher lock.
    nohup bash "$project/run.sh" >"$log" 2>&1 </dev/null 9>&- &
    server_pid=$!
    deadline=$((SECONDS + 115))
    until ready; do
        if ! kill -0 "$server_pid" 2>/dev/null; then
            # Another existing instance may have finished starting.
            ready && break
            fail "DocWeave could not start. Check $log"
        fi
        (( SECONDS < deadline )) || fail "DocWeave took too long to start. Check $log"
        sleep 0.5
    done
fi
flock -u 9
exec 9>&-

# Prefer Google Chrome, with the default browser as a fallback.
for browser in google-chrome google-chrome-stable chromium xdg-open; do
    if command -v "$browser" >/dev/null 2>&1; then
        nohup "$browser" "$url" >/dev/null 2>&1 </dev/null &
        printf 'DocWeave is ready: %s\n' "$url"
        exit 0
    fi
done
fail "No supported browser found. Open $url manually."
LAUNCH
} > "$launcher"
chmod 755 "$launcher"

# Use the system document icon. Desktop entries do not execute via a shell.
python3 - "$launcher" "$entry" <<'PY'
import pathlib, sys
launcher, filename = sys.argv[1:]
# Escape reserved characters for the quoted Exec argument, then for the
# desktop-entry string parser. Percent signs must not become field codes.
escaped = launcher.replace("%", "%%")
for c in ['\\', '"', '$', '`']:
    escaped = escaped.replace(c, '\\' + c)
escaped = escaped.replace('\\', '\\\\')
pathlib.Path(filename).write_text(
    '[Desktop Entry]\n'
    'Version=1.0\n'
    'Type=Application\n'
    'Name=DocWeave\n'
    'Comment=Format documents and research papers\n'
    f'Exec="{escaped}"\n'
    'Icon=x-office-document\n'
    'Terminal=false\n'
    'Categories=Office;WordProcessor;\n'
    'StartupNotify=false\n',
    encoding='utf-8')
PY
chmod 644 "$entry"
if command -v desktop-file-validate >/dev/null; then
    desktop-file-validate "$entry"
fi
if command -v update-desktop-database >/dev/null; then
    update-desktop-database "$app_dir" >/dev/null 2>&1 || true
fi

desktop="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
[[ -n "$desktop" ]] || desktop="$HOME/Desktop"
mkdir -p "$desktop"
# Some desktops set the desktop directory to HOME to disable it.
if [[ "$desktop" != "$HOME" ]]; then
    install -m 755 "$entry" "$desktop/DocWeave.desktop"
    if command -v gio >/dev/null; then
        gio set "$desktop/DocWeave.desktop" metadata::trusted true >/dev/null 2>&1 || true
    fi
    printf 'Desktop icon: %s\n' "$desktop/DocWeave.desktop"
fi
printf 'Application menu: DocWeave\n'
printf 'Starting DocWeave in Chrome now...\n'
exec "$launcher"

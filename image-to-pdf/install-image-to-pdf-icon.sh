#!/usr/bin/env bash
# Install a desktop and application-menu launcher for Image to PDF.
set -euo pipefail

SOURCE="${1:-$HOME/Downloads/image-to-pdf}"
BIN_DIR="$HOME/.local/bin"
BIN="$BIN_DIR/image-to-pdf"
APPS="$HOME/.local/share/applications"
DESKTOP="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
DESKTOP="${DESKTOP:-$HOME/Desktop}"
if [[ "$DESKTOP" == "$HOME" ]]; then DESKTOP="$HOME/Desktop"; fi

mkdir -p "$BIN_DIR" "$APPS" "$DESKTOP"
if [[ -f "$SOURCE" && -x "$SOURCE" ]]; then
    if [[ ! "$SOURCE" -ef "$BIN" ]]; then
        install -m 755 -- "$SOURCE" "$BIN"
    fi
elif [[ -x "$BIN" ]]; then
    echo "Using existing executable: $BIN"
elif [[ -f "$HOME/Downloads/image_to_pdf.go" ]]; then
    command -v go >/dev/null || { echo "Install Go first: sudo apt install golang-go" >&2; exit 1; }
    go build -o "$BIN" "$HOME/Downloads/image_to_pdf.go"
else
    echo "Could not find the compiled program at $SOURCE." >&2
    echo "Supply its path: bash $0 /path/to/image-to-pdf" >&2
    exit 1
fi

LAUNCHER="$APPS/image-to-pdf.desktop"
# Escape backslashes, quotes, dollars and backticks for a quoted desktop Exec argument.
EXEC_PATH="${BIN//\\/\\\\}"
EXEC_PATH="${EXEC_PATH//\"/\\\"}"
EXEC_PATH="${EXEC_PATH//\$/\\\$}"
EXEC_PATH="${EXEC_PATH//\`/\\\`}"
EXEC_PATH="${EXEC_PATH//%/%%}"
cat > "$LAUNCHER" <<EOF
[Desktop Entry]
Type=Application
Name=Image to PDF
Comment=Convert and combine images into PDF documents
Exec="$EXEC_PATH" -gui
Icon=application-pdf
Terminal=true
Categories=Graphics;Utility;
StartupNotify=false
EOF

chmod 755 "$LAUNCHER"
install -m 755 -- "$LAUNCHER" "$DESKTOP/image-to-pdf.desktop"

# Refresh KDE's application menu if the relevant utility is available.
if command -v kbuildsycoca6 >/dev/null; then
    kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
elif command -v kbuildsycoca5 >/dev/null; then
    kbuildsycoca5 --noincremental >/dev/null 2>&1 || true
fi

printf 'Installed desktop icon: %s\n' "$DESKTOP/image-to-pdf.desktop"
printf 'Installed application menu entry: %s\n' "$LAUNCHER"
echo 'To pin it: search for Image to PDF in the application menu, right-click, then choose Pin to Task Manager (or Add to Panel).'
echo 'Keep the program terminal open while using the browser-based converter. Close it to stop the program.'

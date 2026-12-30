#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if (( EUID == 0 )); then echo "Run this installer as your regular desktop user, not sudo. It requests sudo only for apt packages." >&2;exit 1;fi
launch=true
for arg in "$@"; do case "$arg" in --no-launch) launch=false;; *) echo "Usage: $0 [--no-launch]" >&2;exit 2;; esac;done
sudo apt-get update
sudo apt-get install -y golang-go curl xdg-utils python3 python3-venv
if [[ ! -x .venv/bin/python ]]; then python3 -m venv .venv; fi
.venv/bin/python -m pip install --disable-pip-version-check 'pypdf>=5,<7'
.venv/bin/python -I -c 'from pypdf import PdfReader, PdfWriter; from pypdf.annotations import Text' 
go version
go test ./...
go build -trimpath -o "pdf-toolkit" .
echo "PDF Toolkit installed."
if "$launch"; then exec bash ./run.sh;fi
echo "Start with ./run.sh"

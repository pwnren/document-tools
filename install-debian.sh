#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if (( EUID == 0 )); then echo "Run this installer as your regular desktop user, not sudo. It requests sudo only for apt packages." >&2;exit 1;fi
launch=true
for arg in "$@"; do case "$arg" in --no-launch) launch=false;; *) echo "Usage: $0 [--no-launch]" >&2;exit 2;; esac;done
sudo apt-get update
sudo apt-get install -y golang-go curl xdg-utils poppler-utils

go version
go test ./...
go build -trimpath -o "researchvault" .
echo "ResearchVault installed."
if "$launch"; then exec bash ./run.sh;fi
echo "Start with ./run.sh"

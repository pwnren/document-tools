#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if ! command -v go >/dev/null 2>&1 || ! go version 2>/dev/null | grep -q '^go version go'; then
  echo "Install Go 1.22+ first (on Debian: sudo apt install golang-go)."
  exit 1
fi
go build -o memoryroots .
exec ./memoryroots "$@"

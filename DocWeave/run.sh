#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if [[ ! -x docweave ]]; then go build -trimpath -o docweave .; fi
if [[ $# -gt 0 ]]; then exec ./docweave "$@"; fi
exec ./docweave --serve

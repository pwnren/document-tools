#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
sudo apt-get update
sudo apt-get install -y golang-go pandoc python3 python3-reportlab python3-pil fonts-dejavu-core
if [[ "${1:-}" == "--legacy-doc" ]]; then sudo apt-get install -y libreoffice-writer; fi
go version
go build -trimpath -o docweave .
echo "Installed. Start with ./run.sh"

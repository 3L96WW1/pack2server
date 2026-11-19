#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w" \
  -o dist/pack2server-cli-linux-amd64 ./cmd/pack2server-cli
echo "Built: dist/pack2server-cli-linux-amd64"

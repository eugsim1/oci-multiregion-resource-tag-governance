#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="${PROJECT_DIR}/bin"

mkdir -p "${BIN_DIR}"

# Remove only the five known outputs from this project's bin directory.
rm -f \
  "${BIN_DIR}/namespace-manager" \
  "${BIN_DIR}/compute-tag-manager" \
  "${BIN_DIR}/adb-tag-manager" \
  "${BIN_DIR}/network-tag-manager" \
  "${BIN_DIR}/oke-tag-manager"

cd "${PROJECT_DIR}"
export CGO_ENABLED="${CGO_ENABLED:-0}"

go test ./...
go build -buildvcs=false -trimpath -o "${BIN_DIR}/namespace-manager" ./cmd/namespace-manager
go build -buildvcs=false -trimpath -o "${BIN_DIR}/compute-tag-manager" ./cmd/compute-tag-manager
go build -buildvcs=false -trimpath -o "${BIN_DIR}/adb-tag-manager" ./cmd/adb-tag-manager
go build -buildvcs=false -trimpath -o "${BIN_DIR}/network-tag-manager" ./cmd/network-tag-manager
go build -buildvcs=false -trimpath -o "${BIN_DIR}/oke-tag-manager" ./cmd/oke-tag-manager

printf 'Built binaries in %s\n' "${BIN_DIR}"
sha256sum "${BIN_DIR}"/*

#!/bin/sh
set -eu
case "$(uname -m)" in
  x86_64|amd64) bin=updater-linux-amd64 ;;
  aarch64|arm64) bin=updater-linux-arm64 ;;
  *) echo "unsupported arch: $(uname -m)" >&2; exit 1 ;;
esac
exec "/lzcapp/pkg/content/$bin" \
  -addr "${UPDATER_ADDR:-0.0.0.0:8080}" \
  -data "${UPDATER_STATE_DIR:-/lzcapp/var}" \
  -lpks "${UPDATER_LPK_DIR:-/lpks}" \
  -pkgm-run "${UPDATER_PKGM_RUN:-/pkgm-run}"

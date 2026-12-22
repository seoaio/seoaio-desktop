#!/bin/sh
# Builds SEOAIO Desktop for macOS (Intel and Apple chips) and for Windows on this Mac, with the address of
# SEOAIO filled in, into build/release. GitHub Actions does the same for a tag (.github/workflows/release.yml),
# and builds for Linux too.
# Usage: ./release.sh [address of SEOAIO], by default https://seoaio.org. Needs Wails (README.md).
set -eu
cd "$(dirname "$0")"
[ "$(uname)" = Darwin ] || { echo "build on macOS: the app for macOS is built only there" >&2; exit 1; }
server=${1:-https://seoaio.org}
flags="-X seoaio/desktop/internal/seoaio.DefaultServer=$server"

# The interface is built once; -s and -skipbindings keep Wails from installing packages or
# rewriting frontend/wailsjs. -trimpath: the programs do not carry the folders of this computer.
(cd frontend && npm run build)
wails build -s -skipbindings -clean -trimpath -platform darwin/universal -ldflags "$flags"
# With a Developer ID (SEOAIO_SIGN_IDENTITY, see scripts/sign-macos.sh), macOS opens the app without a warning.
if [ -n "${SEOAIO_SIGN_IDENTITY:-}" ]; then scripts/sign-macos.sh; else echo "not signed with a Developer ID" >&2; fi
scripts/pack.sh macos
# -clean empties build/bin, so the app for macOS is packed before.
wails build -s -skipbindings -clean -trimpath -platform windows/amd64 -ldflags "$flags"
scripts/pack.sh windows

(cd build/release && shasum -a 256 seoaio-desktop-macos.zip seoaio-desktop-windows.zip >SHA256SUMS.txt)
ls -l build/release

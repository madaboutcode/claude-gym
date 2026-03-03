#!/usr/bin/env bash
set -euo pipefail

# Build claude-gym binary into bin/ so `bin/cgym` (the npm wrapper) finds it.
# Usage:
#   ./build.sh          # Build for current platform
#   ./build.sh release  # Cross-compile all release targets

BINARY_NAME="cgym-bin"
BIN_DIR="bin"
VERSION=$(grep '"version"' package.json | head -1 | sed 's/.*"version": "\(.*\)".*/\1/')

build_one() {
  local goos=$1 goarch=$2 suffix=${3:-}
  local output="${BIN_DIR}/${BINARY_NAME}${suffix}"

  echo "Building ${goos}/${goarch} → ${output}"
  CGO_ENABLED=1 GOOS="${goos}" GOARCH="${goarch}" go build -ldflags="-s -w" -o "${output}" .
}

build_release_target() {
  local goos=$1 goarch=$2 suffix=${3:-}
  local bin_name="cgym-${goos}-${goarch}${suffix}"
  local archive_name="claude-gym_v${VERSION}_${goos}_${goarch}"

  echo "Building ${goos}/${goarch}..."
  CGO_ENABLED=1 GOOS="${goos}" GOARCH="${goarch}" go build -ldflags="-s -w" -o "dist/${bin_name}" .

  if [ "${goos}" = "windows" ]; then
    (cd dist && zip "${archive_name}.zip" "${bin_name}")
  else
    (cd dist && tar czf "${archive_name}.tar.gz" "${bin_name}")
  fi
}

case "${1:-}" in
  release)
    echo "Cross-compiling v${VERSION} for all targets..."
    mkdir -p dist

    # Note: cross-compiling CGO (Raylib + systray) requires platform toolchains.
    # For CI, use goreleaser or platform-specific runners.
    # This builds natively for the current platform only as a sanity check.
    build_release_target "$(go env GOOS)" "$(go env GOARCH)"

    echo ""
    echo "Built in dist/:"
    ls -lh dist/
    echo ""
    echo "For full cross-compilation, use CI with platform-specific runners."
    ;;

  *)
    echo "Building v${VERSION} for $(go env GOOS)/$(go env GOARCH)..."
    mkdir -p "${BIN_DIR}"
    build_one "$(go env GOOS)" "$(go env GOARCH)"
    echo "Done. Run with: bin/cgym or ./bin/cgym-bin"
    ;;
esac

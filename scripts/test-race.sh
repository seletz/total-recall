#!/usr/bin/env bash
set -euo pipefail

# Run all tests of the root module with the race detector, except
# internal/screenshot, which runs without it (#622). That package renders
# every shot through the TUI against the demo archive; the race detector
# instruments every memory access of the SQLite library and makes this more
# than ten times slower, past the timeout on a CI runner. The renders are
# synchronous (screenshot.Render), and the TUI packages keep their own tests
# under the race detector. `mise run test:race` and the CI call this script.

cd "$(dirname "$0")/.."

packages=$(go list ./... | grep -v '/internal/screenshot$')
# The race detector needs cgo on linux.
# shellcheck disable=SC2086 # one argument per package
CGO_ENABLED=1 go test -race -timeout 20m $packages
CGO_ENABLED=0 go test -timeout 10m ./internal/screenshot

#!/usr/bin/env bash
set -euo pipefail

# Run the tests of the root module with the race detector, except
# internal/screenshot, which runs without it (#622). That package renders
# every shot through the TUI against the demo archive; the race detector
# instruments every memory access of the SQLite library and makes this more
# than ten times slower, past the timeout on a CI runner. The renders are
# synchronous (screenshot.Render), and the TUI packages keep their own tests
# under the race detector.
#
# Usage: scripts/test-race.sh [all|store|rest]
#
# `mise run test:race` runs all of it. The CI runs "store" and "rest" as
# parallel jobs: internal/store alone takes more than half of the timeout
# on a runner.

PART=${1:-all}
case "$PART" in
  all | store | rest) ;;
  *) echo "usage: $0 [all|store|rest]" >&2; exit 2 ;;
esac

cd "$(dirname "$0")/.."

# race runs the named packages under the race detector, which needs cgo on
# linux.
race() {
  CGO_ENABLED=1 go test -race -timeout 20m "$@"
}

if [ "$PART" = store ]; then
  race ./internal/store
  exit
fi

skip='/internal/screenshot$'
if [ "$PART" = rest ]; then
  skip='/internal/(screenshot|store)$'
fi
packages=$(go list ./... | grep -Ev "$skip")
# shellcheck disable=SC2086 # one argument per package
race $packages
CGO_ENABLED=0 go test -timeout 10m ./internal/screenshot

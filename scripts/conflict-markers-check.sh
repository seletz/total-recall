#!/usr/bin/env bash
set -euo pipefail

# Find merge conflict markers left in tracked files: lines that start with
# <<<<<<<, ||||||| (diff3 base) or >>>>>>> followed by a space or the end
# of the line. A lone ======= is not checked, it is a valid Markdown
# heading underline. Prints every hit and exits 1 if there is one.
# `mise run lint` and the CI call it.
#
# Usage: scripts/conflict-markers-check.sh

ROOT=$(cd "$(dirname "$0")/.." && pwd)
if git -C "$ROOT" grep -nE '^(<<<<<<<|\|\|\|\|\|\|\||>>>>>>>)( |$)' -- \
	'*.go' '*.md' '*.toml' '*.yml' '*.yaml' '*.sh' '*.sql' '*.json' '*.txt' '*.golden'; then
	echo "conflict markers found (see above)" >&2
	exit 1
fi

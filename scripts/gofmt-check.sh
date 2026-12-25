#!/bin/sh
# Fail when a tracked Go file is not formatted. Covers every module of the
# repository, also analytics/, which go vet and golangci-lint of the root
# module do not see (#595).
cd "$(dirname "$0")/.." || exit 1
out=$(git ls-files -z '*.go' | xargs -0 gofmt -l) || exit 1
if [ -n "$out" ]; then
	printf 'gofmt: not formatted (run gofmt -w):\n%s\n' "$out" >&2
	exit 1
fi

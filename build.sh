#!/bin/sh
# Every check, then the builds. The hooks run this on a copy, and CI runs it too.
#     ./build.sh [race]
# race runs the tests under the race detector. Needs macOS or Windows, and a C compiler on macOS.
# TESTING.md lists the checks that only CI runs.
set -eu
cd "$(dirname "$0")"

# A Git program started from the desktop may not have the shell's PATH.
if ! command -v go >/dev/null 2>&1; then
    PATH="$PATH:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin"
    export PATH
    command -v go >/dev/null 2>&1 || { echo "Go is not installed, or not on PATH" >&2; exit 1; }
fi

output=$(mktemp -d "${TMPDIR:-/tmp}/punchline-build.XXXXXX")
trap 'rm -rf "$output"' EXIT

for script in build.sh scripts/record-demo.sh .githooks/*.sh .githooks/commit-msg .githooks/pre-commit .githooks/pre-push .githooks/tests/*.sh; do
    sh -n "$script"
done
bash -n scripts/macos/punchline.sh

unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "not formatted with gofmt:" "$unformatted" >&2; exit 1; }
go mod tidy -diff

go vet ./...
# The import boundary, network, typography and naming checks are among the tests.
if [ "${1:-}" = race ]; then
    CGO_ENABLED=1 go test -race -count=1 ./...
else
    go test -count=1 ./...
fi
go build -o "$output/" ./cmd/...

# Windows without cgo, as the install script builds it.
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
mkdir "$output/amd64" "$output/arm64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$output/amd64/" ./cmd/...
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -o "$output/arm64/" ./cmd/...
echo "build.sh: every check passed"

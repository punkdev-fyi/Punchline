#!/bin/sh
# Makes the README's demonstration, docs/images/punchline-demo.gif. cmd/mkdemo
# draws all of it: the call, the face and the keys are invented, and no camera is
# used. Only the menu bar icon is Punchline's own. An installed Punchline is left
# alone. POSIX sh, from anywhere:
#
#     sh scripts/record-demo.sh [FILE]

set -eu

repository_root=$(cd "$(dirname "$0")/.." && pwd)
output_file=${1:-"$repository_root/docs/images/punchline-demo.gif"}
case $output_file in
    /*) ;;
    *) output_file=$PWD/$output_file ;;
esac
cd "$repository_root"

mkdir -p "$(dirname "$output_file")"
# Made beside the old one, so a failure leaves that as it was.
trap 'rm -f "$output_file.new"' EXIT
go run ./cmd/mkdemo -out "$output_file.new"
mv "$output_file.new" "$output_file"
printf 'record-demo: made %s\n' "$output_file"

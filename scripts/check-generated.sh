#!/bin/sh
set -eu
task_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
task_tmp=$(mktemp -d)
trap 'rm -rf "$task_tmp"' EXIT HUP INT TERM
cd "$task_root"
cp sqlc.yaml "$task_tmp/sqlc.yaml"
cp -R migrations queries "$task_tmp/"
"${SQLC:-sqlc}" generate -f "$task_tmp/sqlc.yaml"
diff -ru --exclude=.gitkeep internal/database/sqlc "$task_tmp/internal/database/sqlc"

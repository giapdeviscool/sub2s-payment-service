#!/bin/sh
set -eu

if [ "${1:-}" = "api" ] || [ "${1:-}" = "air" ]; then
    init-keys
    migrate up
    if [ -n "${ADMIN_PASSWORD:-}" ]; then
        seed
    fi
fi

exec "$@"

#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ ! -x .bin/goose ]; then
    mkdir -p .bin
    GOBIN="$PWD/.bin" go install -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb no_turso' github.com/pressly/goose/v3/cmd/goose@v3.30.2
fi
# Use the local Compose password without putting it in command arguments.
export PGPASSWORD="$(sed -n 's/^POSTGRES_PASSWORD=//p' .env)"
: "${PGPASSWORD:?Missing POSTGRES_PASSWORD in .env}"
export GOOSE_DRIVER=postgres
export GOOSE_DBSTRING='host=127.0.0.1 port=15432 user=stockflow dbname=stockflow sslmode=disable'
exec .bin/goose -dir migrations "$@"

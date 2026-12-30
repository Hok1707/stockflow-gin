# StockFlow API

StockFlow is a Go REST API for organization-scoped product and inventory data.

## Run locally

Start PostgreSQL with Docker, apply the Goose migrations, then set `POSTGRES_PASSWORD` and `STOCKFLOW_ORG_ID` in `.env`.

```sh
go run ./cmd/stockflow
```

The API listens on `127.0.0.1:8081` by default. Set `STOCKFLOW_PORT` to use another port.

## Test

Run unit and HTTP tests without PostgreSQL:

```sh
go test ./...
```

Run PostgreSQL integration tests after starting the local database:

```sh
STOCKFLOW_TEST_DB=1 go test ./...
```

## Project layout

```text
cmd/stockflow/       process entry point and signal handling
internal/stockflow/  API, domain types, PostgreSQL access, and tests
migrations/          Goose SQL migrations
sql/                 lesson queries and exercises
```

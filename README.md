# go-order-api

A small REST API for a coffee shop's menu and orders, written in Go. It is a
portfolio project: the domain is simple on purpose, so the code can show how I
structure a service, handle money and concurrency, and test it.

- Go 1.23, [Gin](https://github.com/gin-gonic/gin), MySQL (CI tests on 8.0; also tested on 5.7)
- Plain `database/sql`, no ORM
- Structured JSON logs with `log/slog`
- Unit tests, plus integration tests against a real MySQL
- Docker image and GitHub Actions CI

## Run it

With Docker:

```sh
docker compose up --build
```

The API listens on `http://localhost:8080` and creates its tables and some
sample menus on start.

```sh
# Public: read the menu
curl http://localhost:8080/v1/menus

# Needs the API key from docker-compose.yml
curl -X POST http://localhost:8080/v1/orders \
  -H "X-API-Key: local-dev-key-change-me" \
  -H "Content-Type: application/json" \
  -d '{"customer_name":"Budi","items":[{"menu_id":1,"qty":2,"note":"less sugar"},{"menu_id":5,"qty":1}]}'

curl -X PATCH http://localhost:8080/v1/orders/1/status \
  -H "X-API-Key: local-dev-key-change-me" \
  -H "Content-Type: application/json" \
  -d '{"status":"paid"}'
```

Without Docker for the API, start only the database with
`docker compose up mysql`, set the variables from `.env.example`, then
`go run ./cmd/api`.

## Endpoints

| Method | Path | Auth | What it does |
|---|---|---|---|
| GET | `/healthz` | – | `200` if the database answers, `503` if not |
| GET | `/v1/menus` | – | List menus. Query: `category`, `available=true`, `page`, `limit` (max 100) |
| GET | `/v1/menus/{id}` | – | One menu |
| POST | `/v1/menus` | API key | Create a menu |
| PUT | `/v1/menus/{id}` | API key | Replace a menu |
| POST | `/v1/orders` | API key | Place an order |
| GET | `/v1/orders/{id}` | API key | One order with its items |
| PATCH | `/v1/orders/{id}/status` | API key | Move an order to its next status |

Every response is JSON. Success is `{"data": ...}`, lists add
`"meta": {"page", "limit", "total"}`, and errors look like this:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "some fields are invalid",
    "fields": { "items[0].qty": "must be between 1 and 99" },
    "request_id": "6f1c0e5b9a7d4c21b3e8f0a2d4c6b8e1"
  }
}
```

`code` is stable, so clients can check it. `request_id` is also in the
`X-Request-ID` header and in the log line for that request.

## Design decisions

**Money is an integer number of rupiah.** Floating point cannot store most
decimal amounts exactly. Tax is rounded half up to a whole rupiah, and the tests
check the rounding at the .5 boundary.

**The client never sends prices.** An order lists menu IDs and quantities; the
service reads prices from the database. Each order item stores the name and price
at the time of sale, so changing a menu later does not change past orders.

**Order status has explicit rules.** `pending` can become `paid` or `cancelled`,
and `paid` can become `completed`. Anything else is a `409`.

**Two requests cannot both change the same order.** If two cashiers press "paid"
at the same moment, the update runs as
`UPDATE ... SET status = 'paid' WHERE id = ? AND status = 'pending'`. Only one
request matches the row; the other gets a `409` and can reload. An integration
test fires 10 updates at once and checks that exactly one wins.

**An order and its items are saved in one transaction.** There is never an
order without items.

**Errors are typed, not strings.** The service returns `apperror.Error` values
with a kind (invalid, not found, conflict). The HTTP layer maps the kind to a
status code. Any other error becomes a generic `500`, and the details go only to
the log.

**Validation reports every problem at once**, with the field name, instead of
stopping at the first one.

**Dependencies are wired by hand in `main.go`.** The graph is small, and plain
constructors are easy to follow without a DI framework.

**Interfaces are defined where they are used.** The order service needs only
`GetMany` from the menu store, so it asks for exactly that.

**Migrations are plain SQL files** embedded in the binary. They run in name order,
under a MySQL named lock, so two instances starting together do not apply the
same migration twice.

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `DB_DSN` | required | e.g. `app:app@tcp(localhost:3307)/order_api` |
| `API_KEY` | required | At least 16 characters |
| `APP_ENV` | `production` | `development` turns on Gin's debug output |
| `HTTP_ADDR` | `:8080` | |
| `TAX_PERCENT` | `10` | 0 to 100 |
| `AUTO_MIGRATE` | `false` | Apply migrations on start |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## Tests

```sh
go test ./...                     # unit tests, no database needed

docker compose up -d mysql        # then the integration tests:
TEST_DB_DSN='app:app@tcp(localhost:3307)/order_api_test' go test -tags=integration ./...
```

On Windows PowerShell, set the variable with
`$env:TEST_DB_DSN = 'app:app@tcp(localhost:3307)/order_api_test'`.

CI runs `gofmt`, `go vet`, `staticcheck`, all tests with the race detector
against MySQL 8, and a Docker build.

## Project layout

```
cmd/api/              main: config, database, routes, graceful shutdown
internal/
  apperror/           typed errors that map to HTTP status codes
  config/             settings from environment variables
  database/           connection pool and embedded SQL migrations
  httpx/              JSON responses, request parsing, middleware
  menu/               menu model, service, MySQL store, handlers
  order/              order model, service, MySQL store, handlers
  server/             router
  integration/        tests against a real MySQL (build tag: integration)
```

Code is grouped by feature. Each feature keeps its service, store and handlers
together, so a change to orders stays in one folder.

## Not done yet

- Listing and searching orders
- Idempotency keys, so a retried "place order" request cannot create two orders
- An OpenAPI description of the endpoints
- Users and roles instead of one shared API key

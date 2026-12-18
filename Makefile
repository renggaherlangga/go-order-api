.PHONY: run test test-integration lint up down

run:
	go run ./cmd/api

test:
	go test ./...

# Needs the MySQL from docker-compose.yml: start it with `make up` first.
test-integration:
	TEST_DB_DSN='app:app@tcp(localhost:3307)/order_api_test' go test -count=1 -tags=integration ./...

lint:
	test -z "$$(gofmt -l .)"
	go vet -tags=integration ./...
	go run honnef.co/go/tools/cmd/staticcheck@2024.1.1 -tags=integration ./...

up:
	docker compose up --build

# Stops the containers and deletes the local database volume.
down:
	docker compose down -v

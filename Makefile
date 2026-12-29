.PHONY: run build migrate test vet lint docker-up docker-down tidy

APP_BIN := bin/core-api
MIGRATE_BIN := bin/migrate

tidy:
	go mod tidy

build:
	go build -o $(APP_BIN) ./cmd/api
	go build -o $(MIGRATE_BIN) ./cmd/migrate

run:
	go run ./cmd/api

migrate:
	go run ./cmd/migrate

test:
	go test -race -v ./...

vet:
	go vet ./...

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

# lee el .env para que DATABASE_URL, PORT, etc. lleguen a los comandos
-include .env
export

MIGRATIONS := internal/database/migrations

run:
	go run ./cmd/api

build:
	go build -o bin/gopure ./cmd/api

test:
	go test ./...

fmt:
	go fmt ./...

tidy:
	go mod tidy
	go mod verify

clean:
	rm -rf bin

# genera internal/store a partir de los .sql
sqlc:
	sqlc generate

# make migration name=users
migration:
	goose -dir $(MIGRATIONS) create $(name) sql

migrate-up:
	goose -dir $(MIGRATIONS) postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir $(MIGRATIONS) postgres "$(DATABASE_URL)" down

# instala las herramientas que usa este Makefile
tools:
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	go install github.com/pressly/goose/v3/cmd/goose@latest

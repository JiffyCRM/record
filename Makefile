.PHONY: generate migrate run test build docker-build

generate:
	@echo "Generating protobuf stubs..."
	@./scripts/generate.sh

migrate:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

run:
	go run ./cmd/server

test:
	go test ./... -count=1

build:
	go build -o bin/record-server ./cmd/server
	go build -o bin/record-migrate ./cmd/migrate

docker-build:
	docker build -t record:$$(cat VERSION) .

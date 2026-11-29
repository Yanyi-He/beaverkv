.PHONY: build run test vet fmt fmt-check check bench docker-up docker-down

build:
	mkdir -p bin
	go build -trimpath -o bin/beaverkv-server ./cmd/server
	go build -trimpath -o bin/beaverkv-client ./cmd/client

run:
	go run ./cmd/server -mode=standalone -listen=127.0.0.1:7070

test:
	go test -race -coverprofile=coverage.out ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }

check: fmt-check vet test build

bench:
	go test ./benchmarks -run '^$$' -bench . -benchmem

docker-up:
	docker compose -f deploy/compose.yml up --build -d

docker-down:
	docker compose -f deploy/compose.yml down

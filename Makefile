.PHONY: build run test test-process fuzz vet fmt fmt-check check bench docker-up docker-down secure-init

build:
	mkdir -p bin
	go build -trimpath -o bin/beaverkv-server ./cmd/server
	go build -trimpath -o bin/beaverkv-client ./cmd/client
	go build -trimpath -o bin/beaverkv-operator ./cmd/operator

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

test-process:
	go test -race -count=1 -tags=process -run TestProcess -timeout=120s ./tests

fuzz:
	go test ./internal/storage -run '^$$' -fuzz FuzzWALRecovery -fuzztime 10s
	go test ./internal/statemachine -run '^$$' -fuzz FuzzDeterministicSnapshotReplay -fuzztime 10s

check: fmt-check vet test build test-process

secure-init: build
	./bin/beaverkv-operator init -out data/secure -cluster-id beaverkv-local

bench:
	go test ./benchmarks -run '^$$' -bench . -benchmem

docker-up:
	docker compose -f deploy/compose.yml up --build -d

docker-down:
	docker compose -f deploy/compose.yml down

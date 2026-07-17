.PHONY: fmt fmt-check vet test test-race build run check clean

fmt:
	gofmt -w $$(find . -name '*.go' -type f)

fmt-check:
	test -z "$$(gofmt -l .)"

vet:
	go vet ./...

test:
	go test ./...

test-race:
	go test -race ./...

build:
	mkdir -p bin
	go build -o bin/identity-service ./cmd/server

run:
	go run ./cmd/server

check: fmt-check vet test test-race

clean:
	rm -rf bin coverage.out

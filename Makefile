.PHONY: fmt vet lint test build run

fmt:
	gofmt -w .

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test -race ./...

build:
	go build -o bin/alert-engine .

run:
	go run . serve
.PHONY: all fmt lint test cover build clean

all: lint test

fmt:
	golangci-lint fmt ./...

lint:
	go vet ./...
	golangci-lint run ./...

test:
	go test -race -count=1 ./...

cover:
	go test -race -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

build:
	./go-build.bash

clean:
	rm -rf build coverage.out

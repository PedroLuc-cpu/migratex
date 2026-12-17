.PHONY: build test vet
build:
	go build -o bin/ ./cmd/migrate

test:
	go test ./...

vet:
	go vet ./...

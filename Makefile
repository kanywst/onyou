.PHONY: build test lint vuln format clean

BINARY_NAME=specstatus

build:
	go build -o $(BINARY_NAME) .

test:
	go test -race -cover ./...

lint:
	golangci-lint run ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

format:
	go fmt ./...
	go mod tidy

clean:
	go clean
	rm -f $(BINARY_NAME)

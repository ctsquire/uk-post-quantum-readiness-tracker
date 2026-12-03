.PHONY: check fmt vet lint test validate build site

check: fmt vet lint test validate

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run: gofmt -w ." && exit 1)

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -race ./...

validate:
	go run ./cmd/pqtracker validate

site:
	go run ./cmd/pqtracker build -out site

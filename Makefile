.PHONY: run test check build up down
run:
	go run ./cmd/api
test:
	go test -race ./...
check: test
	go vet ./...
	test -z "$$(gofmt -l cmd internal migrations)"
build:
	go build -o api ./cmd/api
up:
	docker compose up --build -d
down:
	docker compose down

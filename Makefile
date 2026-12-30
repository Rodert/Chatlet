.PHONY: run build test
run:
	go run ./backend/cmd/server
build:
	go build ./backend/cmd/server
test:
	go test ./...

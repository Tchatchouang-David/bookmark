.PHONY: run build tidy

run:
	go run .

build:
	go build -o bin/bookmark .

tidy:
	go mod tidy

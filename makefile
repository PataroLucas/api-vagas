.PHONY: default run run-with-docs build test docs sync clean
# Variables
APP_NAME=api-vagas

# Tasks
default: run-with-docs

run:
	@go run main.go
run-with-docs:
	@swag init
	@go run main.go
build:
	@go build -o $(APP_NAME) main.go
test:
	@go test ./...
docs:
	@swag init
sync:
	@go run . sync
clean:
	@rm -f $(APP_NAME)
	@rm -rf ./docs

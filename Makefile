BIN_DIR := bin
BIN := $(BIN_DIR)/sqlengine

.PHONY: all build run clean test

all: build

build:
	mkdir -p $(BIN_DIR)
	go build -o $(BIN) ./cmd/sqlengine

run: build
	$(BIN)

test:
	go test ./...

clean:
	rm -rf $(BIN_DIR)

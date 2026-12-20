MAIN_PATH = cmd/app/main.go
BIN_NAME = bin/tokigura
GOOSE_ENV ?= .env.dev
MIGRATIONS_DIR = internal/core/database/migrations

define run_goose
	@db_url="$$DATABASE_URL"; \
	if [ -z "$$db_url" ] && [ -f "$(GOOSE_ENV)" ]; then \
		db_url="$$(sed -n 's/^DATABASE_URL=//p' "$(GOOSE_ENV)" | head -n 1)"; \
	fi; \
	if [ -z "$$db_url" ]; then \
		echo "DATABASE_URL is not set (checked environment and $(GOOSE_ENV))"; \
		exit 1; \
	fi; \
	goose -dir $(MIGRATIONS_DIR) postgres "$$db_url" $(1)
endef

.PHONY: run build test lint fmt \
        mg-create mg-up mg-down mg-status \
        dev-clean

run:
	GO_DEV=1 go run $(MAIN_PATH)

build:
	go build -ldflags="-s -w" -trimpath -o $(BIN_NAME) $(MAIN_PATH)
	@echo "Build complete: $(BIN_NAME)"

test:
	go test -v -race ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

mg-create:
	@if [ -z "$(name)" ]; then \
		echo "Specify migration name. Example: make mg-create name=init"; \
		exit 1; \
	fi
	goose -dir $(MIGRATIONS_DIR) create $(name) sql

mg-up:
	$(call run_goose,up)

mg-down:
	$(call run_goose,down)

mg-status:
	$(call run_goose,status)

dev-clean:
	rm -rf bin

.DEFAULT_GOAL := help

GO      ?= go
PKGS    ?= ./...
SQL_RUN ?= TestOrder_PlaceOrder_Oversell

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## Compile all packages
	$(GO) build $(PKGS)

.PHONY: test
test: ## Run unit + integration tests (needs Docker)
	$(GO) test -count=1 $(PKGS)

.PHONY: test-unit
test-unit: ## Run unit tests only, no Docker
	$(GO) test -count=1 -short $(PKGS)

.PHONY: test-v
test-v: ## Run all tests verbosely
	$(GO) test -count=1 -v $(PKGS)

.PHONY: test-sql
test-sql: ## Run SQL_RUN tests printing SQL incl. BEGIN/COMMIT/ROLLBACK (make test-sql SQL_RUN=TestCurrent_)
	TXDEMO_LOG_SQL=1 $(GO) test -count=1 -v -run '$(SQL_RUN)' ./pkg/service/

.PHONY: vet
vet: ## Run go vet
	$(GO) vet $(PKGS)

.PHONY: fmt
fmt: ## Format code with gofmt
	gofmt -w .

.PHONY: fmt-check
fmt-check: ## Fail if any file needs gofmt
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "needs gofmt:"; echo "$$out"; exit 1; fi

.PHONY: tidy
tidy: ## Tidy go.mod / go.sum
	$(GO) mod tidy

.PHONY: check
check: fmt-check vet test ## fmt-check + vet + all tests

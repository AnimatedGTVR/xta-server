BINARY   := xtaserver
VERSION  := 1.0.0
DEV_DB   := ./dev.db
LISTEN   := :8743

.PHONY: build run tidy test clean vendor dev-setup

build:
	go build -ldflags "-s -w -X main.version=$(VERSION)" -o $(BINARY) ./cmd/xtaserver

run: build
	XTA_DB_PATH=$(DEV_DB) \
	XTA_LISTEN=$(LISTEN) \
	XTA_JWT_SECRET=dev-secret-change-me \
	XTA_ADMIN_TOKEN=dev-admin-token \
	./$(BINARY)

tidy:
	go mod tidy

vendor:
	go mod vendor

test:
	go test ./...

clean:
	rm -f $(BINARY) $(DEV_DB)

# nix-based build (no local Go required)
nix-build:
	nix-shell --run "go build -ldflags '-s -w' -o $(BINARY) ./cmd/xtaserver"

nix-run:
	nix-shell --run "go run ./cmd/xtaserver"

nix-dev:
	nix-shell

# Quick smoke test against a running server
smoke: ADMIN_TOKEN ?= dev-admin-token
smoke: SERVER ?= http://localhost:8743
smoke:
	@echo "--- health ---"
	curl -sf $(SERVER)/healthz | jq .
	@echo "--- create org ---"
	curl -sf -X POST $(SERVER)/api/v1/admin/orgs \
		-H "X-Admin-Token: $(ADMIN_TOKEN)" \
		-H "Content-Type: application/json" \
		-d '{"name":"testorg","display_name":"Test Org"}' | jq .
	@echo "--- create user ---"
	curl -sf -X POST $(SERVER)/api/v1/admin/orgs/testorg/users \
		-H "X-Admin-Token: $(ADMIN_TOKEN)" \
		-H "Content-Type: application/json" \
		-d '{"username":"admin","password":"changeme","role":"admin","email":"admin@testorg"}' | jq .
	@echo "--- create enrollment token ---"
	curl -sf -X POST $(SERVER)/api/v1/admin/orgs/testorg/enrollment-tokens \
		-H "X-Admin-Token: $(ADMIN_TOKEN)" \
		-H "Content-Type: application/json" \
		-d '{"label":"dev-machine","single_use":false}' | jq .

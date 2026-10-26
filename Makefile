.PHONY: build check generate run run-browser setup smoke

LIGHTPANDA_VERSION := 1.0.2
LIGHTPANDA_ASSET := lightpanda-$(shell uname -m | sed 's/arm64/aarch64/')-$(shell uname -s | tr A-Z a-z | sed 's/darwin/macos/')

build:
	mkdir -p bin
	go build -o bin/pagelode ./cmd/pagelode

check:
	go test ./...
	go vet ./...
	go test -race ./...
	cd browser-service && npm run check

generate:
	sqlc generate

run:
	go run ./cmd/pagelode serve

run-browser:
	cd browser-service && BROWSER_SERVICE_LIGHTPANDA_PATH=$(CURDIR)/bin/lightpanda npm run dev

setup:
	go mod download
	cd browser-service && npm ci
	cd browser-service && npx patchright install chromium
	mkdir -p bin
	curl -fsSLo bin/lightpanda https://github.com/lightpanda-io/browser/releases/download/$(LIGHTPANDA_VERSION)/$(LIGHTPANDA_ASSET)
	chmod 0755 bin/lightpanda

smoke:
	./scripts/smoke.sh

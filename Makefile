
GO ?= go
OUTPUT ?= gorvix
EMBED_DIST := backend/internal/webui/dist

.PHONY: build web embed backend test clean

build: web embed backend

web:
	cd web && npm ci && npm run build

embed:
	rm -rf $(EMBED_DIST)
	mkdir -p $(EMBED_DIST)
	cp -R web/dist/. $(EMBED_DIST)/

backend:
	cd backend && CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o ../$(OUTPUT) ./cmd/gorvix

test:
	cd backend && $(GO) vet ./... && $(GO) test ./...

clean:
	rm -f gorvix gorvix-linux-amd64 gorvix-linux-arm64
	rm -rf $(EMBED_DIST)
	mkdir -p $(EMBED_DIST)
	git checkout -- $(EMBED_DIST)/index.html 2>/dev/null || true

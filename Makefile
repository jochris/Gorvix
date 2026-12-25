# Gorvix build: frontend di-embed ke binary backend, satu file satu port.
#
#   make build   build frontend + salin dist ke embed + compile ./gorvix
#   make test    go vet + go test backend
#   make clean   hapus binary dan kembalikan placeholder embed
#
# GOOS/GOARCH bisa dioverride buat cross-compile, mis.
#   make build GOOS=linux GOARCH=arm64 OUTPUT=gorvix-linux-arm64

GO ?= go
OUTPUT ?= gorvix
EMBED_DIST := backend/internal/webui/dist

.PHONY: build web embed backend test clean

build: web embed backend

web:
	cd web && npm ci && npm run build

# Salin hasil build frontend ke folder embed backend. Isi folder ini
# selain placeholder index.html tidak masuk git (lihat .gitignore).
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

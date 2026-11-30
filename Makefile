VERSION ?= 1.1.5
BINARY  := wghub

.PHONY: all frontend build pack clean dev

all: build

frontend:
	cd frontend && npm install && npm run build
	rm -rf internal/webui/dist
	cp -r frontend/dist internal/webui/dist
	find internal/webui/dist -type f \( -name "*.js" -o -name "*.css" -o -name "*.html" -o -name "*.svg" -o -name "*.json" \) -exec gzip -9 -f {} \;

build: frontend
	CGO_ENABLED=0 go build -trimpath -tags embedui -ldflags "-s -w -X main.buildVersion=$(VERSION)" -o $(BINARY) ./cmd/wghub

pack: build
	upx --best --lzma $(BINARY)

dev:
	go run ./cmd/wghub --dev --port 9090 --data /tmp/wghub-dev

clean:
	rm -rf $(BINARY) internal/webui/dist frontend/dist

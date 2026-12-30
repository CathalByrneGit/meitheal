.PHONY: ui build test

# Rebuild the web UI (Svelte 5 + kit-ui) into web/static, which the binary
# embeds. The built files are committed, so `make build` needs no Node.
ui:
	cd web/ui && npm ci --ignore-scripts && npm run check && npm test && npm run build

build:
	CGO_ENABLED=0 go build -trimpath -o bin/meitheal ./cmd/meitheal

test:
	go vet ./... && go test -race ./...

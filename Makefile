.PHONY: build web test lint demo

build:
	sh build.sh

web:
	bun run build

test:
	cd backend && go test ./...
	bun run test

lint:
	bun run lint
	bun run typecheck

demo: build
	./content/updater-linux-amd64 -demo -data /tmp/watchtower -lpks /tmp/watchtower/lpks -addr 127.0.0.1:8080

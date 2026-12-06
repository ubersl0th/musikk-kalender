TAILWIND_VERSION ?= v4.3.5
UNAME_S := $(shell uname -s | tr A-Z a-z)
UNAME_M := $(shell uname -m | sed 's/x86_64/x64/;s/aarch64/arm64/')
TAILWIND_OS := $(if $(filter darwin,$(UNAME_S)),macos,linux)

.PHONY: dev build css generate test tools docker clean

## dev: hot-reload dev server (http://localhost:7331)
dev: tools css
	templier

## build: production binary in bin/app (assets embedded)
build: css generate
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/app .

css: bin/tailwindcss
	./bin/tailwindcss -i assets/css/globals.css -o assets/css/output.css --minify

generate:
	go tool templ generate

test: generate
	go test ./...

tools: bin/tailwindcss
	@command -v templier >/dev/null || go install github.com/romshark/templier@latest

bin/tailwindcss:
	mkdir -p bin
	curl -fsSL -o $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TAILWIND_OS)-$(UNAME_M)
	chmod +x $@

docker:
	docker build -t musikk-kalender .

clean:
	rm -rf bin assets/css/output.css

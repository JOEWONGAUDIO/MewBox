# Prefer a private Go toolchain when present. No global installation required.
GO := go
ifneq ($(wildcard $(CURDIR)/.local/toolchain/go/bin/go),)
GO := $(CURDIR)/.local/toolchain/go/bin/go
export PATH := $(CURDIR)/.local/toolchain/go/bin:$(PATH)
export GOCACHE := $(CURDIR)/.local/cache/gobuild
export GOPATH := $(CURDIR)/.local/cache/gopath
endif
ifneq ($(wildcard $(CURDIR)/.local/toolchain/node/bin/node),)
export PATH := $(CURDIR)/.local/toolchain/node/bin:$(PATH)
endif
.PHONY: cores test verify ui ui-test fpk fpk-ui-test spk spk-ui-test
cores:
	sh scripts/fetch-cores.sh

fpk:
	python3 scripts/build-fpk.py

fpk-ui-test:
	python3 scripts/build-fpk.py --ui-test

spk:
	python3 scripts/build-spk.py

spk-ui-test:
	python3 scripts/build-spk.py --ui-test

ui:
	cd web && pnpm install --frozen-lockfile && pnpm run build
	test -s web/dist/index.html
	mkdir -p cmd/mewbox/ui dist
	cp web/dist/index.html cmd/mewbox/ui/index.html
	cp web/dist/index.html dist/MewBox-panel.html

ui-test: ui
	@set -eu; \
	dir="$(CURDIR)/.local/cores/$$(go env GOOS)-$$(go env GOARCH)"; \
	if [ ! -x "$$dir/mihomo" ] || [ ! -x "$$dir/concord" ]; then $(MAKE) cores; fi; \
	go build -o .local/ui-test-bin ./cmd/mewbox; \
	cd web && CORE_DIR="$$dir" pnpm run test

test:
	"$(GO)" test -race -count=1 ./...
	"$(GO)" vet ./...

verify:
	@set -eu; \
	dir="$(CURDIR)/.local/cores/$$(go env GOOS)-$$(go env GOARCH)"; \
	if [ ! -x "$$dir/mihomo" ] || [ ! -x "$$dir/concord" ]; then $(MAKE) cores; fi; \
	TEST_CORE_DIR="$$dir" go test -count=1 ./...; \
	CORE_DIR="$$dir" go run ./cmd/mewbox verify

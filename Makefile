BINARY := baumkuchen
CONFIG ?= baumkuchen.yml
# every setting lives in $(CONFIG), so there is one place to change a folder or
# a name. The program reads the file and makes a folder in it relative to the
# file, so DIST stays empty here and the program gives the folder. Give one on
# the command line to override it, relative to where you stand:
#   make export DIST=out
DIST   ?=
export DIST
POSTS  ?= $(shell awk '$$1=="posts:" {print $$2}' $(CONFIG))

# where the finished programs are written, and where the posts come from when
# one is put inside a program
BUILD   ?= build
CONTENT ?=

# install for the current user by default; PREFIX and DESTDIR allow a system
# install or a staged package without changing the build
PREFIX  ?= $(HOME)/.local
DESTDIR ?=

# the name the program gives for itself: the last tag, or the commit
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse HEAD 2>/dev/null || echo none)
# the day the program was made. SOURCE_DATE_EPOCH makes the build the same
# every time, so the same source gives the same file twice.
DATE    ?= $(shell date -u -d "@$${SOURCE_DATE_EPOCH:-$$(date +%s)}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: help setup link build release install releases bundle run lint check test cover clean new audit stats smoke export verify

help: ## Show the targets
	@grep -E '^[a-z]+:.*##' $(MAKEFILE_LIST) | sed -e 's/:.*## /|/' | awk -F'|' '{printf "  %-9s %s\n", $$1, $$2}'

setup: ## Link the posts folder, then download and verify the Go modules
	@POSTS=$(POSTS) scripts/link-posts.sh
	go mod download
	go mod verify

build: ## Compile the server into ./$(BINARY)
	go build -trimpath -o $(BINARY) .

release: ## The finished program, with its name in it, into ./$(BUILD)
	@mkdir -p $(BUILD)
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BUILD)/$(BINARY) .
	@$(BUILD)/$(BINARY) version

install: release ## Install the finished program into $(PREFIX)/bin
	install -d "$(DESTDIR)$(PREFIX)/bin"
	install -m 755 "$(BUILD)/$(BINARY)" "$(DESTDIR)$(PREFIX)/bin/$(BINARY)"

releases: ## The finished program for every system it runs on
	@mkdir -p $(BUILD)
	@for os in linux darwin windows; do \
		for arch in amd64 arm64; do \
			ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
			CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath \
				-ldflags '$(LDFLAGS)' -o $(BUILD)/$(BINARY)-$(VERSION)-$$os-$$arch$$ext . || exit 1; \
		done; \
	done
	@cd $(BUILD) && { sha256sum $(BINARY)-$(VERSION)-* 2>/dev/null \
		|| shasum -a 256 $(BINARY)-$(VERSION)-*; } > sha256sums.txt
	@ls -l $(BUILD)

bundle: ## One file with the program and the posts inside it (CONTENT=folder)
	@test -n "$(CONTENT)" || { echo "bundle: name the folder with the posts: make bundle CONTENT=~/blog"; exit 1; }
	@$(MAKE) --no-print-directory release
	$(BUILD)/$(BINARY) bundle $(CONTENT) -o $(BUILD)/$(BINARY)-bundle
	@echo "$(BUILD)/$(BINARY)-bundle holds the program and the posts from $(CONTENT)"

run: ## Start the server, on the address in $(CONFIG)
	go run . serve --config $(CONFIG) --dev

lint: ## Repair the format, then report what is left
	gofmt -w -s .
	go fix ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run --fix ./...; \
	else \
		echo "note: golangci-lint is not installed, gofmt and vet only"; \
	fi
	go vet ./...

check: ## Report problems but change no file
	@test -z "$$(gofmt -l .)" || { echo "gofmt: these files need a repair:"; gofmt -l .; exit 1; }
	go vet ./...

test: ## Run the tests
	go test ./...

cover: ## Run the tests and report what they cover
	@go test ./... -coverprofile=.cover.out >/dev/null
	@printf 'the package  '; go test ./internal/... -coverprofile=.pkg.out 2>/dev/null | tail -1
	@printf 'everything   '; go tool cover -func=.cover.out | tail -1
	@echo "(the package count covers the site, the content and the bundle;"
	@echo " the whole count adds main.go, which is the command line and the"
	@echo " commands, and holds their tests)"
	@echo "for the lines themselves: go test ./... -coverprofile=.cover.out && go tool cover -html=.cover.out"
	@rm -f .cover.out .pkg.out

export: ## Build the static site into the folder $(CONFIG) names, or DIST, with no draft
	@if [ -n "$$DIST" ]; then case "$$DIST" in /|.|..|"$$HOME"|"$$HOME"/) \
		echo "export: refusing to clean '$$DIST'"; exit 1;; esac; fi
	@$(MAKE) --no-print-directory release
	$(BUILD)/$(BINARY) build --config "$(CONFIG)" $${DIST:+--out "$$DIST"} --clean

verify: ## Say what is wrong with the posts, and stop on an error
	go run . check --config $(CONFIG) --strict

link: ## Point ./posts at the folder where the posts live
	@POSTS=$(POSTS) scripts/link-posts.sh $(TO)

new: ## Start a new draft; it asks for the title
	@POSTS=$(POSTS) scripts/new-draft.sh

audit: ## What is written, and what is wrong with it
	@POSTS=$(POSTS) scripts/audit.sh

stats: ## The same table, with the numbers only
	@POSTS=$(POSTS) scripts/audit.sh --table

smoke: ## Prove the finished program stands on its own, with the source away
	scripts/smoke.sh

clean: ## Remove the compiled programs
	rm -f $(BINARY) .cover.out .pkg.out
	rm -rf $(BUILD)

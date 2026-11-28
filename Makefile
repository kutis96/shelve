GO      ?= go
SRC     ?= ../oneday.comesfrom.space
ADDR    ?= :4000

.PHONY: all build test run check oracle clean

all: build

# Static binary, no cgo — must stay this way (NFR-4, FR-14).
build:
	CGO_ENABLED=0 $(GO) build -o bin/shelve ./cmd/shelve

test:
	CGO_ENABLED=0 $(GO) test ./...

# Serve the real site with live rebuild (M4).
run:
	$(GO) run ./cmd/shelve serve -a $(ADDR) $(SRC)

# Verify every concrete path documented in this repo against the oracle.
check:
	./scripts/verify-urls.sh

# Rebuild the Jekyll reference output (ground truth) in the site repo.
oracle:
	(cd $(SRC) && bundle exec jekyll build)
	@echo "oracle refreshed: $(SRC)/_site"

clean:
	rm -rf bin _site

GO      ?= go
SRC     ?= ../oneday.comesfrom.space
ADDR    ?= :4000

.PHONY: all build test run check diffcheck oracle clean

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

# Semantic diff of a fresh shelve build against the Jekyll oracle (M3 gate).
diffcheck:
	rm -rf /tmp/shelve-out
	CGO_ENABLED=0 $(GO) run ./cmd/shelve build -o /tmp/shelve-out $(SRC)
	python3 scripts/diffcheck.py /tmp/shelve-out $(SRC)/_site

# Rebuild the Jekyll reference output (ground truth) in the site repo.
oracle:
	(cd $(SRC) && bundle exec jekyll build)
	@echo "oracle refreshed: $(SRC)/_site"

clean:
	rm -rf bin _site

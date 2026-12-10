# Local entry points for the terminal page. CI runs `lint`, `test`, `cover` and
# `package`, one step per target.
#
# The browser shell is plain ES modules with no build step, so its entry points
# are a syntax check and the Node test runner; both are part of `lint` and
# `test`. `cover` runs the same unit suites with coverage and fails below
# COVERAGE_MIN for the Go statements and the JS lines alike. `package` is the
# build entry: the only way an installable artifact is produced. Nothing here
# publishes.

SHELL := /bin/sh
GO ?= go
NODE ?= node
ARTIFACT_DIR ?= dist
COVERAGE_MIN ?= 80
COVER_PROFILE ?= coverage.out
JS_COVER_LOG ?= js-coverage.log
JS_LCOV ?= js-coverage.lcov
JS_LOADED_LIST ?= js-coverage-loaded.txt
GO_PACKAGES := ./app/... ./terminal/... ./internal/... ./cmd/...
GO_COVER_PKGS := ./app/...,./terminal/...,./internal/...,./cmd/...
NODE_TESTS := tests/shell/*.test.js

.PHONY: all build package verify fmt-check vet js-check lint test js-test cover go-cover js-cover clean

all: lint test

build:
	$(GO) build ./...

# package writes the extension package kos-sdk produces and its digest sidecar.
package:
	$(GO) run ./cmd/package -output $(ARTIFACT_DIR)

verify: fmt-check vet js-check

fmt-check:
	@unformatted=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt required for:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(GO) vet ./...

js-check:
	@for file in $$(git ls-files '*.js'); do $(NODE) --check "$$file" || exit 1; done

lint: verify

test: js-test
	$(GO) test ./...

js-test:
	$(NODE) --test $(NODE_TESTS)

# cover is the unit coverage gate: both suites run, and either one below
# COVERAGE_MIN fails the target.
cover: go-cover js-cover
	@rm -f $(COVER_PROFILE)

# go-cover compares the profile's own statement counts, so the numerator and
# denominator are the raw numbers rather than a rounded summary. A block can
# appear once per test binary; the largest count is the one that counts.
go-cover:
	$(GO) test $(GO_PACKAGES) -covermode=set -coverprofile=$(COVER_PROFILE) -coverpkg=$(GO_COVER_PKGS)
	@awk -v minimum=$(COVERAGE_MIN) 'NR > 1 { \
		if (!($$1 in counts) || $$3 > counts[$$1]) counts[$$1] = $$3; \
		statements[$$1] = $$2 \
	} END { \
		for (block in statements) { \
			total += statements[block]; \
			if (counts[block] > 0) covered += statements[block]; \
		} \
		if (total == 0) { print "go coverage: no statements measured"; exit 1 } \
		percent = 100 * covered / total; \
		printf "go coverage: %d/%d statements (%.2f%%), minimum %.0f%%\n", covered, total, percent, minimum; \
		if (percent < minimum) { print "go coverage is below the minimum"; exit 1 } \
	}' $(COVER_PROFILE)

# js-cover counts every script under assets/, including files in subdirectories
# that the packer ships. The Node test run writes LCOV, and
# scripts/js-coverage.mjs counts each shipped file's hits and total source lines
# from that report by full relative path: a report that carries a file the
# package does not ship fails, and when the loader manifest is supplied a
# shipped file without a coverage record fails too. tests/shell/
# production_modules.test.js discovers and loads the whole set and records it,
# so a script no test exercises still counts as uncovered instead of dropping
# out of the denominator.
js-cover:
	@rm -f $(JS_LCOV) $(JS_LOADED_LIST); \
	JS_COVERAGE_LOADED=$(JS_LOADED_LIST) $(NODE) --test --experimental-test-coverage --test-coverage-include='assets/**/*.js' --test-reporter=spec --test-reporter-destination=stdout --test-reporter=lcov --test-reporter-destination=$(JS_LCOV) $(NODE_TESTS) > $(JS_COVER_LOG) 2>&1; status=$$?; cat $(JS_COVER_LOG); [ $$status -eq 0 ] || exit $$status
	@$(NODE) scripts/js-coverage.mjs $(JS_LCOV) $(COVERAGE_MIN) $(CURDIR) $(JS_LOADED_LIST)

clean:
	rm -rf $(ARTIFACT_DIR) $(COVER_PROFILE) $(JS_COVER_LOG) $(JS_LCOV) $(JS_LOADED_LIST)

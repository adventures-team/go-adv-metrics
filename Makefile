GO = go
GOSRC = $(shell find . -type f -name '*.go')
TEST_TIMEOUT = 10s
LINT_TIMEOUT = 5m

.PHONY: all
all: format deps test full-lint doc

.PHONY: deps
deps:
	$(GO) mod tidy -v && $(GO) mod verify

.PHONY: lint
lint:
	golangci-lint run --timeout=$(LINT_TIMEOUT) --build-tags=golangci --new-from-rev=origin/$(shell (grep -s DEFAULT_BRANCH: .gitlab-ci.yml | cut -d: -f2 | sed 's/^\s*$$/master/' | tr -d ' \t'; echo master) | head -n1) ./...
#	golangci-lint run --timeout=$(LINT_TIMEOUT) --build-tags=golangci,integration --new-from-rev=origin/$(shell (grep -s DEFAULT_BRANCH: .gitlab-ci.yml | cut -d: -f2 | sed 's/^\s*$$/master/' | tr -d ' \t'; echo master) | head -n1) ./...

.PHONY: full-lint
full-lint:
	golangci-lint run --build-tags=golangci ./...
#	golangci-lint run --build-tags=golangci,integration ./...

.PHONY: format
format:
	find . -name '*.go' | xargs $(GO) tool goimports -local github.com/adventures-team/ -l -w

.PHONY: test
test:
	$(GO) test $(GOFLAGS) -v     \
	    -timeout $(TEST_TIMEOUT) \
	    -race                    \
	    -covermode atomic        \
	    -coverprofile cover.out  \
	    -coverpkg ./...          \
	    ./...
	$(GO) tool cover -html cover.out -o cover.html

.PHONY: bench
bench:
	$(GO) test $(GOFLAGS) -v -bench . ./...

.PHONY: generate
generate: generate-mocks

.PHONY: generate-mocks
generate-mocks:
	$(GO) tool mockgen -destination internal/test/mock/onlineconf/mock_onlineconf.go -typed -package mockonlineconf . OnlineConf

.PHONY: doc
doc: docs/DOCUMENTATION.md # doc/index.html

docs/DOCUMENTATION.md: $(GOSRC)
	gomarkdoc --tags gomarkdoc --output $@ ./...

doc/index.html: $(GOSRC)
	godoc-static -destination=doc .

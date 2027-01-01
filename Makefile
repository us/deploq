VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE    ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS  = -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test clean dist release lint vet

build:
	CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o deploq ./cmd/deploq

test:
	go test ./... -v -count=1

vet:
	go vet ./...

lint: vet
	@which golangci-lint > /dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed, skipping"

clean:
	rm -f deploq deploq-linux-amd64

# The files of a GitHub release. CI builds them on every change, so that a
# release is never the first time this runs.
DIST = linux-amd64 linux-arm64 darwin-amd64 darwin-arm64

dist: $(DIST:%=dist/deploq-%)
	cd dist && sha256sum $(DIST:%=deploq-%) > checksums.txt

dist/deploq-%: FORCE
	CGO_ENABLED=0 GOOS=$(word 1,$(subst -, ,$*)) GOARCH=$(word 2,$(subst -, ,$*)) go build -ldflags '$(LDFLAGS)' -o $@ ./cmd/deploq

FORCE:

release:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags '$(LDFLAGS)' -o deploq-linux-amd64 ./cmd/deploq
	@echo "Built deploq-linux-amd64 ($(VERSION))"

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))/../..)
GO ?= go
PYTHON ?= python3
GOOS ?= linux
GOARCH ?= arm64
CGO_ENABLED ?= 0
OUTPUT ?= $(ROOT)/cmd/link/q05-link
export Q05_HOST Q05_ISSUE_GATE

.PHONY: all build test check-build-config clean
.NOTPARALLEL: build

all: build

build: check-build-config test
	cd $(ROOT) && GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=$(CGO_ENABLED) $(GO) build -ldflags "-X q05/internal/issue.Gate=$$Q05_ISSUE_GATE" -o "$(OUTPUT)" ./cmd/link

check-build-config:
	$(PYTHON) "$(ROOT)/scripts/build_config.py"

test:
	cd $(ROOT) && $(GO) test ./cmd/link

clean:
	rm -f "$(OUTPUT)"

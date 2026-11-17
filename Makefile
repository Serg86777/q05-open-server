GO ?= go
NPM ?= npm
PYTHON ?= python3
GOOS ?= linux
GOARCH ?= amd64
CGO_ENABLED ?= 0
IMAGE ?= q05-server:local
export Q05_HOST Q05_ISSUE_GATE

ARCHIVE ?= q05-server-$(GOOS)-$(GOARCH).tar.gz

.PHONY: frontend build link apk test docker archive clean check-build-config
.NOTPARALLEL: build

frontend:
	cd web/miniapp && $(NPM) ci && $(NPM) run build

check-build-config:
	python3 scripts/build_config.py

build: check-build-config frontend
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=$(CGO_ENABLED) $(GO) build -ldflags "-X q05/internal/config.BuildHost=$$Q05_HOST -X q05/internal/issue.Gate=$$Q05_ISSUE_GATE" -o q05-server.bin ./cmd/server

link:
	$(MAKE) -C cmd/link build

apk:
	$(PYTHON) apk/build_apk.py

test: frontend
	$(GO) test ./...

docker: build
	docker build -t $(IMAGE) .

archive: build
	tar -czf $(ARCHIVE) q05-server.bin Dockerfile bigdatasettings config/docker-compose.yml config/docker-compose.proxy.yml config/config.example.json config/config.vps.example.json certs/README.md scripts/gen-certs.sh

clean:
	rm -f q05-server.bin

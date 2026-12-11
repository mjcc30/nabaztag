APP       := nabaztag-ai
MODULE    := github.com/mjcc30/nabaztag/apps/nabaztag-ai
BIN       := bin/$(APP)
PI_USER   ?= pi
PI_HOST   ?= nabaztag.local
PI_DIR    ?= /home/$(PI_USER)/$(APP)

GO        ?= go
GOFLAGS   := CGO_ENABLED=0

.PHONY: build build-arm64 deploy vet test run clean

build:
	$(GOFLAGS) $(GO) build -o $(BIN) ./cmd/$(APP)

build-arm64:
	GOOS=linux GOARCH=arm64 $(GOFLAGS) $(GO) build -trimpath -ldflags="-s -w" -o $(BIN)-arm64 ./cmd/$(APP)

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

deploy: build-arm64
	scp $(BIN)-arm64 $(PI_USER)@$(PI_HOST):$(PI_DIR)/$(APP)
	scp scripts/hwcheck.sh $(PI_USER)@$(PI_HOST):$(PI_DIR)/hwcheck.sh
	ssh $(PI_USER)@$(PI_HOST) "chmod +x $(PI_DIR)/$(APP) $(PI_DIR)/hwcheck.sh"

run: deploy
	ssh $(PI_USER)@$(PI_HOST) "$(PI_DIR)/$(APP) -selftest"

clean:
	rm -rf bin

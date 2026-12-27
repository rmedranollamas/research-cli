GO ?= $(shell command -v go 2>/dev/null || echo /usr/local/go/bin/go)
GOPATH_BIN := $(shell $(GO) env GOPATH 2>/dev/null)/bin
export PATH := $(GOPATH_BIN):/usr/local/go/bin:$(PATH)

MODULE := $(shell $(GO) list -m)
NILAWAY_FLAGS ?= -include-pkgs=$(MODULE)
RACE_FLAG ?= -race

.PHONY: verify vet lint nilaway test

verify: vet lint nilaway test

vet:
	$(GO) vet ./...

lint:
	golangci-lint run ./...

nilaway:
	@if command -v nilaway >/dev/null 2>&1; then \
		nilaway $(NILAWAY_FLAGS) ./...; \
	else \
		$(GO) run go.uber.org/nilaway/cmd/nilaway@latest $(NILAWAY_FLAGS) ./...; \
	fi

test:
	$(GO) test $(RACE_FLAG) -shuffle=on ./...

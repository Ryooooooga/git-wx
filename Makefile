VERSION := dev

.PHONY: all
all: build

.PHONY: build
build: deps
	go build -v -ldflags "-X main.version=${VERSION}" -trimpath ./cmd/git-wx/

.PHONY: test
test: deps
	go test ./...

.PHONY: lint
lint:
	golangci-lint run

.PHONY: fmt
fmt:
	golangci-lint fmt

.PHONY: gen
gen:
	go generate -v ./...
	go mod tidy

.PHONY: deps
deps:
	go mod tidy

.PHONY: clean
clean:
	${RM} git-wx

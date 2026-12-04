BINARY := netdoctor
VERSION ?= 0.1.0
LDFLAGS := -s -w -X github.com/Salarvand-Education/Salarvand-NetDoctor/internal/cli.Version=$(VERSION)

.PHONY: all test vet build clean dist

all: test vet build

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/netdoctor

dist:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/netdoctor_$(VERSION)_linux_amd64 ./cmd/netdoctor
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/netdoctor_$(VERSION)_linux_arm64 ./cmd/netdoctor
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/netdoctor_$(VERSION)_linux_arm ./cmd/netdoctor

clean:
	rm -rf $(BINARY) dist
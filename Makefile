BINARY := btstopwatch
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin

.PHONY: build test install clean

build:
	go build -o $(BINARY) .

test:
	go test ./...

install: build
	install -d $(BINDIR)
	install -m 0755 $(BINARY) $(BINDIR)/$(BINARY)

clean:
	rm -f $(BINARY)

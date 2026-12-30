BINARY := bin/devfocus-os

.PHONY: build test pkg install uninstall dev clean

build:
	mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/devfocus-os

test:
	go test -v -race ./...

pkg:
	bash packaging/macos/build-installer.sh

install: build
	sudo ./$(BINARY) install

uninstall:
	sudo /usr/local/bin/devfocus-os uninstall

dev: build
	./$(BINARY) daemon --dev --data-dir ./.dev-data

clean:
	rm -rf bin build dist .dev-data

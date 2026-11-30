BINARY  = zix
PREFIX ?= $(HOME)/.local/bin

# Construit le binaire `zix`.
build:
	go build -o $(BINARY) .

# Installe `zix` dans $(PREFIX) (par défaut ~/.local/bin).
install: build
	mkdir -p $(PREFIX)
	cp $(BINARY) $(PREFIX)/$(BINARY)
	@echo "Installé : $(PREFIX)/$(BINARY)"
	@echo "Vérifie que $(PREFIX) est dans ton PATH."

test:
	go test ./...

# Binaires précompilés pour les testeurs (dans dist/) : zix -version y
# affiche le commit.
VERSION ?= 2.1.0-dev+$(shell git rev-parse --short HEAD)
dist:
	mkdir -p dist
	for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do \
		os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "-X main.Version=$(VERSION)" \
			-o dist/zix-$$os-$$arch$$ext . || exit 1; \
	done
	@ls -l dist

fmt:
	go fmt ./...

clean:
	rm -f $(BINARY)

.PHONY: build install test fmt clean

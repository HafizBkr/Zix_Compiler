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

fmt:
	go fmt ./...

clean:
	rm -f $(BINARY)

.PHONY: build install test fmt clean

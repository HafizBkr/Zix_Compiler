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
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "-X main.Version=$(VERSION) -X main.SiteURL=$(SITE_URL)" \
			-o dist/zix-$$os-$$arch$$ext . || exit 1; \
	done
	@ls -l dist

fmt:
	go fmt ./...

clean:
	rm -f $(BINARY)

.PHONY: build install test fmt clean dist site serve site-test deploy

# Site public (accueil, playground, documentation, installation) dans public/ :
#   make site SITE_URL=https://<compte>.github.io/<dépôt> FEEDBACK_URL=<adresse>
SITE_URL ?= https://hafizbkr.github.io/zix
FEEDBACK_URL ?= https://github.com/HafizBkr/zix/issues
REPO_URL ?= https://github.com/HafizBkr/Zix_Compiler
# Statistiques de visite (https://www.goatcounter.com, gratuit, sans cookie) :
# le code choisi à l'inscription (https://<code>.goatcounter.com). Vide : aucune.
GOATCOUNTER ?= zix
site: dist
	mkdir -p build
	GOOS=js GOARCH=wasm go build -ldflags "-s -w -X main.Version=$(VERSION)" -o build/zix.wasm .
	go run ./cmd/zix-site -out public -url $(SITE_URL) -feedback $(FEEDBACK_URL) -repo $(REPO_URL) \
		-goatcounter "$(GOATCOUNTER)" -version $(VERSION) -wasm build/zix.wasm -dist dist

# Aperçu local du site : http://localhost:8000
serve:
	cd public && python3 -m http.server 8000


# Tests du site (Node) : moteur du playground et les 30 défis.
site-test:
	mkdir -p build
	GOOS=js GOARCH=wasm go build -ldflags "-s -w" -o build/zix.wasm .
	node site/play/test.js build/zix.wasm >/dev/null
	node site/play/challenges.test.js build/zix.wasm

# Publication du site : public/ est un dépôt Git à part (le dépôt public du
# site, ex. GitHub Pages). Première fois :
#   cd public && git init -b main && git remote add origin <url du dépôt public>
deploy: site
	@test -d public/.git || { echo "public/ n'est pas un dépôt Git : voir le commentaire de la cible deploy"; exit 1; }
	cd public && git add -A && (git diff --cached --quiet || git commit -q -m "Site Zix $(VERSION)") && git push -u origin main

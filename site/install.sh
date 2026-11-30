#!/bin/sh
# Installe zix (Linux, macOS) : curl -fsSL @SITE_URL@/install.sh | sh
# Variables : ZIX_INSTALL_DIR (défaut ~/.local/bin), ZIX_BASE (site de téléchargement).
set -eu

BASE="${ZIX_BASE:-@SITE_URL@}"
DEST="${ZIX_INSTALL_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
	linux | darwin) ;;
	*) echo "zix: système non pris en charge : $os (Windows : install.ps1)" >&2; exit 1 ;;
esac
case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) echo "zix: processeur non pris en charge : $(uname -m)" >&2; exit 1 ;;
esac
file="zix-$os-$arch"

fetch() { # url fichier
	if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then wget -q "$1" -O "$2"
	else echo "zix: curl ou wget est nécessaire" >&2; exit 1
	fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
echo "Téléchargement de $file…"
fetch "$BASE/dl/$file" "$tmp/zix"
fetch "$BASE/dl/SHA256SUMS" "$tmp/SHA256SUMS"

want=$(grep " $file\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/zix" | cut -d' ' -f1)
else got=$(shasum -a 256 "$tmp/zix" | cut -d' ' -f1)
fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
	echo "zix: empreinte SHA-256 incorrecte, installation annulée" >&2
	exit 1
fi

mkdir -p "$DEST"
chmod +x "$tmp/zix"
mv "$tmp/zix" "$DEST/zix"
echo "Installé : $DEST/zix ($("$DEST/zix" -version))"

case ":$PATH:" in
	*":$DEST:"*) ;;
	*) echo
	   echo "Ajoute $DEST à ton PATH, par exemple :"
	   echo "  echo 'export PATH=\"$DEST:\$PATH\"' >> ~/.profile && . ~/.profile" ;;
esac

echo
echo "Modes disponibles :"
echo "  zix prog.zix              interpréteur          ✓"
echo "  zix -vm prog.zix          machine virtuelle     ✓"
if command -v go >/dev/null 2>&1; then g="✓"; else g="installe Go 1.23+ (https://go.dev/dl/)"; fi
if command -v gcc >/dev/null 2>&1 || command -v cc >/dev/null 2>&1; then c="✓"; else c="installe gcc ou clang"; fi
echo "  zix -build prog.zix       exécutable via Go     $g"
echo "  zix -build -c prog.zix    exécutable via C      $c"

#!/bin/sh
# Installe zix (Linux, macOS) : curl -fsSL @SITE_URL@/install.sh | sh
# Variables : ZIX_INSTALL_DIR (défaut ~/.local/bin), ZIX_BASE (site de téléchargement).
set -eu

# Messages en français si la langue du système est le français, sinon en anglais.
case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in fr*) FR=1 ;; *) FR= ;; esac
m() { if [ -n "$FR" ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi; }

BASE="${ZIX_BASE:-@SITE_URL@}"
DEST="${ZIX_INSTALL_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
	linux | darwin) ;;
	*) m "zix : système non pris en charge : $os (Windows : install.ps1)" "zix: unsupported system: $os (Windows: install.ps1)" >&2; exit 1 ;;
esac
case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) m "zix : processeur non pris en charge : $(uname -m)" "zix: unsupported processor: $(uname -m)" >&2; exit 1 ;;
esac
file="zix-$os-$arch"

fetch() { # url fichier
	if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then wget -q "$1" -O "$2"
	else m "zix : curl ou wget est nécessaire" "zix: curl or wget is required" >&2; exit 1
	fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
m "Téléchargement de $file…" "Downloading $file…"
fetch "$BASE/dl/$file" "$tmp/zix"
fetch "$BASE/dl/SHA256SUMS" "$tmp/SHA256SUMS"

want=$(grep " $file\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/zix" | cut -d' ' -f1)
else got=$(shasum -a 256 "$tmp/zix" | cut -d' ' -f1)
fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
	m "zix : empreinte SHA-256 incorrecte, installation annulée" "zix: wrong SHA-256 fingerprint, installation cancelled" >&2
	exit 1
fi

# Version déjà installée (mise à jour) : zix X.Y.Z (os/arch, go…) -> X.Y.Z.
old=
if [ -x "$DEST/zix" ]; then
	old=$(ZIX_NO_UPDATE_CHECK=1 "$DEST/zix" -version 2>/dev/null | head -n 1 | cut -d' ' -f2) || old=
fi
mkdir -p "$DEST"
chmod +x "$tmp/zix"
mv "$tmp/zix" "$DEST/zix"
new=$(ZIX_NO_UPDATE_CHECK=1 "$DEST/zix" -version | head -n 1 | cut -d' ' -f2)
if [ -z "$old" ]; then
	m "Installé : $DEST/zix ($new)" "Installed: $DEST/zix ($new)"
elif [ "$old" = "$new" ]; then
	m "Déjà à jour : $DEST/zix ($new)" "Already up to date: $DEST/zix ($new)"
else
	m "Mis à jour : $DEST/zix ($old → $new)" "Updated: $DEST/zix ($old → $new)"
	m "Nouveautés : $BASE/docs/?doc=RELEASE_NOTES" "What's new: $BASE/docs/?doc=RELEASE_NOTES.en"
fi
m "Pour les prochaines mises à jour : zix -update" "For future updates: zix -update"

case ":$PATH:" in
	*":$DEST:"*) ;;
	*) echo
	   m "Ajoute $DEST à ton PATH, par exemple :" "Add $DEST to your PATH, for example:"
	   echo "  echo 'export PATH=\"$DEST:\$PATH\"' >> ~/.profile && . ~/.profile" ;;
esac

echo
m "Modes disponibles :" "Available modes:"
m "  zix prog.zix              interpréteur          ✓" "  zix prog.zix              interpreter           ✓"
m "  zix -vm prog.zix          machine virtuelle     ✓" "  zix -vm prog.zix          virtual machine       ✓"
if command -v go >/dev/null 2>&1; then g="✓"; else g=$(m "installe Go 1.23+ (https://go.dev/dl/)" "install Go 1.23+ (https://go.dev/dl/)"); fi
if command -v gcc >/dev/null 2>&1 || command -v cc >/dev/null 2>&1; then c="✓"; else c=$(m "installe gcc ou clang" "install gcc or clang"); fi
m "  zix -build prog.zix       exécutable via Go     $g" "  zix -build prog.zix       executable via Go     $g"
m "  zix -build -c prog.zix    exécutable via C      $c" "  zix -build -c prog.zix    executable via C      $c"

# Extension VS Code pour Zix

Coloration syntaxique des fichiers `.zix` (mots-clés, types, chaînes, nombres,
fonctions natives) et client du serveur de langage `zix-lsp` (diagnostics
syntaxe / types / ownership, complétion).

## 1. Compiler le serveur de langage

Depuis la racine du dépôt :

```bash
go build -o zix-lsp ./cmd/zix-lsp
cp zix-lsp ~/.local/bin/      # ou tout dossier présent dans le PATH
```

Si `zix-lsp` n'est pas dans le `PATH`, indiquez son chemin dans le paramètre
VS Code `zix.lspPath`.

## 2. Installer l'extension (développement)

```bash
cd editors/vscode
npm install                   # installe vscode-languageclient
cd ..
cp -r vscode ~/.vscode/extensions/zix-language-0.2.0
# puis redémarre VS Code
```

Ouvre un fichier `.zix` : la coloration et le serveur de langage s'activent.
Sans serveur, seule la coloration fonctionne (un message d'erreur est affiché).

## Fonctionnalités du serveur

- diagnostics à la frappe : erreur de syntaxe (la première), erreurs sémantiques
  (placées sur la ligne 1, le checker ne fournit pas de ligne) et erreurs
  d'ownership ;
- complétion : mots-clés, fonctions natives, et fonctions / variables / structs /
  enums de premier niveau du document ;
- le fichier est analysé seul : avec un `import`, les erreurs « undefined
  identifier / function » sont ignorées.

## Contenu

- `package.json` — manifeste de l'extension (paramètre `zix.lspPath`)
- `extension.js` — client LSP
- `language-configuration.json` — commentaires, paires de parenthèses
- `syntaxes/zix.tmLanguage.json` — grammaire TextMate

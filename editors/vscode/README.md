# Extension VS Code pour Zix

Coloration syntaxique des fichiers `.zix` (mots-clés, types, chaînes, nombres,
fonctions natives).

## Installation (développement)

```bash
# copie le dossier dans les extensions VS Code
cp -r editors/vscode ~/.vscode/extensions/zix-language-0.1.0
# puis redémarre VS Code
```

Ouvre un fichier `.zix` : la coloration s'active automatiquement.

## Contenu

- `package.json` — manifeste de l'extension
- `language-configuration.json` — commentaires, paires de parenthèses
- `syntaxes/zix.tmLanguage.json` — grammaire TextMate

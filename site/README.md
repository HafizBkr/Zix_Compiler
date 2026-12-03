# Zix

**Une valeur, un propriétaire. Fini la garde alternée.**
*One value, one owner. No more shared custody.*

Zix est un langage qui se lit comme une recette et range sa mémoire tout seul.
Cinq moteurs : interpréteur, machine virtuelle, compilation native via Go et via
C, et un compilateur écrit en Zix. Ce qui est implémenté et les benchmarks sont
sur le site (section « Où en est Zix »).

Ce dépôt contient son site public : le code de Zix lui-même n’est pas ici.

- **Essayer dans le navigateur** (rien à installer) : @SITE_URL@/play/
- **30 défis avec des personnages** : @SITE_URL@/play/?defis
- **Documentation** : @SITE_URL@/docs/
- **Installer** :
  ```bash
  curl -fsSL @SITE_URL@/install.sh | sh        # Linux, macOS
  ```
  ```powershell
  irm @SITE_URL@/install.ps1 | iex             # Windows (PowerShell)
  ```
- **Mettre à jour / Update** : `zix -update` (`zix -version` dit si une version plus récente existe / tells whether a newer one exists)

## Donner un retour / Feedback

Un bug, un message d'erreur obscur, une idée ? Ouvre une issue dans ce dépôt
avec la sortie de `zix -version`, le programme le plus court qui montre le
problème (le bouton « Partager » du playground donne un lien) et ce que tu
attendais. Guide du testeur : @SITE_URL@/docs/?doc=TESTER

*Found a bug or have an idea? Open an issue here with `zix -version`, the
shortest program showing the problem (the playground's "Share" button gives a
link) and what you expected. Tester guide: @SITE_URL@/docs/?doc=TESTER.en*

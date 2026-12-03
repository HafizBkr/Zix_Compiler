# Tester Zix

Merci de tester Zix ! Cette page dit comment l'installer, quoi essayer en une
demi-heure, ce qui est connu pour ne pas marcher, et comment signaler un
problème. *(English version: [TESTER.en.md](TESTER.en.md).)*

## 1. Essayer tout de suite, ou installer (2 minutes)

**Sans rien installer** : le playground, @SITE_URL@/play/, exécute Zix dans
ton navigateur (interpréteur, machine virtuelle, vérification, C et Go
générés). Un lien « Partager » garde ton programme.

**Installer** (un seul fichier, `zix`, qui contient les quatre modes) :

```bash
curl -fsSL @SITE_URL@/install.sh | sh        # Linux, macOS
```

```powershell
irm @SITE_URL@/install.ps1 | iex             # Windows (PowerShell)
```

Ou télécharge le binaire de ton système sur @SITE_URL@/#installer. Puis :

```bash
zix -version
zix bonjour.zix
```

**Mettre à jour** : `zix -version` dit si une nouvelle version est publiée,
`zix -update` l'installe (relancer la commande d'installation marche aussi).
Avant un rapport de bug, mets-toi à jour et donne la sortie de `zix -version`.

Pour les exécutables natifs : **Go 1.23+** (`zix -build`) et **gcc** ou clang
(`zix -build -c`, Linux et macOS). L'interpréteur et la machine virtuelle n'ont
besoin de rien.

## 2. Quoi essayer (30 minutes)

1. **Lire** le début de [docs/LANGUAGE.md](docs/LANGUAGE.md) (variables,
   fonctions, structs, boucles).
2. **Écrire un petit programme** de ton choix : un compteur de mots, une
   liste de tâches, un jeu du nombre mystère (`input()`, `random_int(n)`), un
   calcul sur un tableau de structs.
3. **Le lancer de quatre façons** et vérifier que la sortie est identique :
   ```bash
   zix prog.zix                       # interpréteur
   zix -vm prog.zix                   # machine virtuelle
   zix -build prog.zix -o prog_go && ./prog_go        # binaire via Go
   zix -build -c prog.zix -o prog_c && ./prog_c       # binaire via gcc
   ```
4. **Faire des erreurs exprès** : variable inconnue, mauvais type d'argument,
   utiliser une liste après l'avoir donnée (`var b = a; print(a)`). Le message
   est-il clair ? La ligne est-elle la bonne ?
5. **Le modèle mémoire** : une fonction qui lit un paramètre l'emprunte ;
   `ref mut` pour modifier la variable de l'appelant ; `clone(x)` pour copier.
   Est-ce que ça t'a bloqué ? Où ?
6. **Les types** : tableaux et maps typés (`array[int]`,
   `map[string, int]`), structs génériques (`Pile[T]`), enums à données avec
   `match`, `Option` / `Result` (`lookup`, `parse_int`). Voir
   [docs/LANGUAGE.md](docs/LANGUAGE.md#tableaux-typés-array-t). Les erreurs de
   type arrivent-elles au bon endroit ?

## 3. Ce qu'on veut savoir

- Ce qui t'a **bloqué** ou **surpris** (même si ce n'est pas un bug).
- Un message d'erreur **incompréhensible**.
- Une **sortie différente** entre `zix`, `-vm`, `-build` et `-build -c`.
- Un **plantage** (panic, segfault, « internal error »).
- Ce qui t'a **manqué** dans le langage ou la bibliothèque.

## 4. Signaler un problème

Va sur @FEEDBACK_URL@ (bouton « Donner un retour » du site) avec :

- la sortie de `zix -version` et ton système ;
- le **programme le plus court** qui montre le problème (dans le playground,
  « Partager » donne un lien) ;
- la commande lancée, ce qui s'est affiché, et ce que tu attendais.

## 5. Limites connues

- Les messages d'erreur sont en anglais (la documentation existe en français
  et en anglais).
- Les paramètres de type n'ont de contrainte que sur les fonctions
  (`func f[T Affichable]`), pas sur les structs génériques (`struct Pile[T]`).
- Pas encore de gestionnaire de paquets ni de débogueur.
- `t[f()] += 1` est refusé (l'indice serait évalué deux fois).
- Le serveur de langage (VS Code, `editors/vscode/`) ne fait que les
  diagnostics et la complétion.
- Le binaire C demande gcc (ou clang), sous Linux et macOS (pas encore sous
  Windows) ; `https` y passe par libcurl si elle est installée. Ses
  expressions régulières sont POSIX et ses majuscules / minuscules Unicode
  limitées aux alphabets latin, grec et cyrillique (voir
  [docs/LANGUAGE.md](docs/LANGUAGE.md#13-outils-et-backends)).
- Une tâche (`spawn`) encore en cours quand `main` se termine est arrêtée,
  comme en Go.

---

## English summary

Try it in the browser at @SITE_URL@/play/, or install with
`curl -fsSL @SITE_URL@/install.sh | sh` (Windows: `irm @SITE_URL@/install.ps1 | iex`). Write a small program, run it with `zix`,
`-vm`, `-build` and `-build -c` (outputs must match), make deliberate
mistakes, and tell us what blocked or surprised you. Report problems at @FEEDBACK_URL@ with `zix -version`, the
shortest program showing the problem, the command, and the actual vs expected
output. Language reference: [docs/LANGUAGE.en.md](docs/LANGUAGE.en.md).

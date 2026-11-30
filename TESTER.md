# Tester Zix

Merci de tester Zix ! Cette page dit comment l'installer, quoi essayer en une
demi-heure, ce qui est connu pour ne pas marcher, et comment signaler un
problème. *(English summary at the end.)*

## 1. Installer (2 minutes)

Il faut **Go 1.23 ou plus** (https://go.dev/dl/). **gcc** ou clang n'est utile
que pour compiler en C natif.

```bash
git clone https://github.com/HafizBkr/Zix_Compiler.git
cd Zix_Compiler
go build -o zix .
./zix -version
./zix examples/demo.zix
```

Sans Go : si un binaire précompilé t'a été donné (`zix-linux-amd64`,
`zix-darwin-arm64`, `zix-windows-amd64.exe`…), il suffit de le lancer ; seule
la compilation native (`-build`) demande Go ou gcc.

## 2. Quoi essayer (30 minutes)

1. **Lire** le début de [docs/LANGUAGE.md](docs/LANGUAGE.md) (variables,
   fonctions, structs, boucles).
2. **Écrire un petit programme** de ton choix : un compteur de mots, une
   liste de tâches, un jeu du nombre mystère (`input()`, `random_int(n)`), un
   calcul sur un tableau de structs.
3. **Le lancer de quatre façons** et vérifier que la sortie est identique :
   ```bash
   ./zix prog.zix                       # interpréteur
   ./zix -vm prog.zix                   # machine virtuelle
   ./zix -build prog.zix -o prog_go && ./prog_go        # binaire via Go
   ./zix -build -c prog.zix -o prog_c && ./prog_c       # binaire via gcc
   ```
4. **Faire des erreurs exprès** : variable inconnue, mauvais type d'argument,
   utiliser une liste après l'avoir donnée (`var b = a; print(a)`). Le message
   est-il clair ? La ligne est-elle la bonne ?
5. **Le modèle mémoire** : une fonction qui lit un paramètre l'emprunte ;
   `ref mut` pour modifier la variable de l'appelant ; `clone(x)` pour copier.
   Est-ce que ça t'a bloqué ? Où ?

## 3. Ce qu'on veut savoir

- Ce qui t'a **bloqué** ou **surpris** (même si ce n'est pas un bug).
- Un message d'erreur **incompréhensible**.
- Une **sortie différente** entre `zix`, `-vm`, `-build` et `-build -c`.
- Un **plantage** (panic, segfault, « internal error »).
- Ce qui t'a **manqué** dans le langage ou la bibliothèque.

## 4. Signaler un problème

Ouvre une issue sur https://github.com/HafizBkr/Zix_Compiler/issues (modèle
« Bug ») avec :

- la sortie de `./zix -version` et ton système ;
- le **programme le plus court** qui montre le problème ;
- la commande lancée, ce qui s'est affiché, et ce que tu attendais.

## 5. Limites connues

- Les messages d'erreur sont en anglais (la documentation existe en français
  et en anglais).
- Pas de génériques sur les structs, pas de maps typées (`map[string, int]`),
  pas d'enums avec données ni de `match`.
- `t[f()] += 1` est refusé (l'indice serait évalué deux fois).
- Le serveur de langage (VS Code, `editors/vscode/`) ne fait que les
  diagnostics et la complétion.
- Le binaire C demande gcc (ou clang) ; `https` y passe par libcurl si elle
  est installée.
- Une tâche (`spawn`) encore en cours quand `main` se termine est arrêtée,
  comme en Go.

---

## English summary

Install Go 1.23+, then `git clone … && cd Zix_Compiler && go build -o zix .`
and `./zix examples/demo.zix`. Write a small program, run it with `zix`,
`-vm`, `-build` and `-build -c` (outputs must match), make deliberate
mistakes, and tell us what blocked or surprised you. Report bugs at
https://github.com/HafizBkr/Zix_Compiler/issues with `./zix -version`, the
shortest program showing the problem, the command, and the actual vs expected
output. Language reference: [docs/LANGUAGE.en.md](docs/LANGUAGE.en.md).

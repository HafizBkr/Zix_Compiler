# Zix Compiler

Zix est un petit langage de programmation et son implémentation de référence,
écrits en Go. Objectif de design : **une syntaxe simple à lire comme Go, avec une
discipline de propriété inspirée de Rust** (modèle d'*ownership* avec
déplacements et emprunts, sans *lifetimes*), vérifiée à la compilation.

## Démarrage rapide

Prérequis : **Go 1.23 ou plus** ; **gcc** (ou clang) seulement pour compiler
en C (`-build -c`).

```bash
git clone https://github.com/HafizBkr/Zix_Compiler.git && cd Zix_Compiler
go build -o zix .                    # ou : make install (copie dans ~/.local/bin)
./zix examples/demo.zix              # exécute un programme
./zix                                # REPL (Ctrl-D pour quitter)
./zix -build -c prog.zix -o prog     # exécutable natif via gcc
```

Un premier programme (`bonjour.zix`) :

```zix
struct Personne { nom string, age int }
func presente(p Personne) { print("Je suis", p.nom, "et j'ai", p.age, "ans"); }

var alice = Personne{nom: "Alice", age: 30};
presente(alice);          // presente ne fait que lire : alice est empruntée
alice.age += 1;
presente(alice);
var noms = ["Bob", "Chloé"];
for n in noms { print("Salut", n); }
```

Tu testes Zix ? Lis [TESTER.md](TESTER.md) : quoi essayer et comment signaler
un problème.

La pipeline est **connectée de bout en bout**, avec **deux backends d'exécution**
qui consomment le même AST :

```
                                              ┌─ Interpréteur (défaut, tree-walking)
source → Lexer → Parser → AST → TypeCheck → OwnershipCheck ─┤
                                              └─ Compilateur → bytecode → VM (-vm)
```

Comme Rust, Zix sépare le *type checking* du *borrow/ownership checking* en deux
passes distinctes.

## Architecture

| Package     | Rôle                                                                 |
|-------------|----------------------------------------------------------------------|
| `token`     | Définition des tokens et des mots-clés.                               |
| `lexer`     | Analyse lexicale (positions ligne/colonne, commentaires `//`).       |
| `ast`       | Nœuds de l'arbre de syntaxe abstraite.                               |
| `parser`    | Analyse syntaxique par **algorithme de Pratt** (précédence correcte).|
| `types`     | Système de types + table de symboles + classification Copy/Move.     |
| `checker`   | Analyse sémantique (portée, arité, cohérence de type).               |
| `ownership` | **Analyse d'ownership** : déplacements et usage-après-déplacement.    |
| `object`    | Valeurs d'exécution + environnement (portées imbriquées).            |
| `interp`    | Interpréteur tree-walking (backend par défaut).                      |
| `code`      | Jeu d'instructions (bytecode) + encodage + désassembleur.            |
| `compiler`  | Compile l'AST en bytecode (backend compilé).                         |
| `vm`        | Machine virtuelle à pile qui exécute le bytecode.                    |
| `transpile` | **Backend natif Go** : génère du Go à partir de l'AST.               |
| `ctranspile`| **Backend natif C** : génère du C (vitesse de C via gcc).             |
| `main.go`   | Orchestration de la pipeline + options CLI.                          |

## Quatre backends d'exécution — tous complets

À partir du même AST (et des mêmes vérifications), **chaque backend couvre tout
le langage** et produit exactement la même sortie que l'interpréteur (vérifié
sur chaque exemple du dépôt par `TestVMParity`, `TestGoBackendParity` et
`TestCBackendParity`) :

| Backend | Comment | `fib(30)` |
|---|---|---|
| **Interpréteur** (défaut) | parcourt l'AST | 0,35 s |
| **VM bytecode** (`-vm`) | compile en bytecode, exécute à la pile | 0,25 s |
| **Go** (`-go`, `-build`) | émet du Go, compilé par `go build` | 0,06 s (dynamique) |
| **C** (`-c`, `-build -c`) | émet un C autonome, compilé par `gcc -O2` | 0,024 s (dynamique) · 0,008 s (typé) |

Les deux transpileurs ont deux modes, choisis automatiquement :
- un mode **typé** (Go / C natifs, `int64`, `string`) — la vitesse native — pour
  les programmes dont on peut prouver qu'il les traduit à l'identique
  (scalaires de types connus, fonctions typées, boucles) ;
- un mode **dynamique** qui couvre tout (closures, `try`, maps, structs,
  flottants, bibliothèque standard…) en s'appuyant sur un runtime : `zrt` en Go,
  `zrt.c` en C (valeurs Zix, mémoire sans ramasse-miettes, `setjmp`/`longjmp`).

La VM et le runtime Go partagent avec l'interpréteur l'implémentation des
opérateurs et de la bibliothèque standard ; le runtime C la réimplémente, avec
les mêmes messages d'erreur.

```bash
zix -build prog.zix -o prog      # exécutable natif via Go (runtime embarqué dans zix)
zix -build -c prog.zix -o prog   # exécutable natif via gcc (un seul fichier C autonome)
zix -go prog.zix                 # voir le Go généré   ·   zix -c prog.zix : voir le C
```

## Modèle mémoire (ownership)

> **Ce que garantit Zix, précisément.** Par défaut (mode strict), toute valeur
> non copiable — tableau, map, struct, closure — a un seul propriétaire (les
> chaînes, immuables, se copient ; un paramètre seulement lu est emprunté) :
> le compilateur refuse l'usage après déplacement, les emprunts mutables en
> conflit, les emprunts stockés ou renvoyés, et copie (au lieu de partager)
> quand le type n'est pas connu. Le **binaire C n'a pas de ramasse-miettes** :
> les libérations sont insérées à la compilation (vérifié par AddressSanitizer).
> L'interpréteur, la VM et le binaire Go s'exécutent sur le ramasse-miettes de
> Go. Une ligne `// zix:shared` garde l'ancien mode partagé (comptage de
> références dans le binaire C ; les cycles n'y sont pas libérés). Détails :
> [docs/LANGUAGE.md](docs/LANGUAGE.md), « Propriété unique ».

- Types **copiés** (`int`, `float`, `bool`, `string`) : réutilisables librement
  (une chaîne est immuable : sa « copie » partage le même texte).
- Types **à propriétaire unique** (tableau, map, struct, closure) : `var b = a`,
  les mettre dans un tableau ou une struct, ou les passer à une fonction qui
  les **garde** (les renvoie, les stocke ou les modifie) **transfère la
  propriété** (« move ») — la source devient invalide. `clone(a)` en fait une
  copie.
- Une fonction qui ne fait que **lire** un paramètre l'**emprunte** : l'appelant
  garde sa variable, sans copie (`presente(alice)` deux fois de suite est
  valide).
- **Lire une variable déplacée = erreur de compilation** (avec la ligne du move).
- Réaffecter une variable déplacée la **réactive**.
- En fin de portée, les valeurs encore possédées sont **libérées (drop)**
  automatiquement, dans l'ordre inverse de leur création — sans ramasse-miettes.
  Une valeur déplacée n'est pas libérée deux fois. Visible avec `-drops` :

  ```
  $ go run . -drops examples/drops.zix
  ...
  [drop] y = donnee
  [drop] b = second
  [drop] a = premier
  ```

```zix
var s = [1, 2, 3];     // tableau : propriétaire unique
var t = s;             // propriété DÉPLACÉE de s vers t
print(t);              // OK
print(s);              // ERREUR : s a été déplacé (clone(s) pour garder une copie)
```

### Emprunts (`ref` / `ref mut`)

Pour utiliser une valeur sans en transférer la propriété, on l'**emprunte** :

- `ref x` : emprunt **partagé** (lecture seule). Plusieurs simultanés autorisés.
- `ref mut x` : emprunt **mutable** (exclusif). Il peut **modifier** la variable
  de l'appelant, et ne peut coexister avec aucun autre emprunt de `x` dans le
  même appel.

```zix
func incr(n ref mut int) { n = n + 1; }   // modifie l'appelant
func lire(s ref string)  { print(s); }    // lit sans prendre la propriété

var c = 0;
incr(ref mut c);
print(c);          // 1

var nom = "Zix";
lire(ref nom);
print(nom);        // OK : nom n'a jamais été déplacé
```

Règles vérifiées à la compilation : emprunter une variable déplacée, écrire via
un `ref` (non mutable), passer `ref x` là où un `ref mut` est attendu, ou
emprunter `x` en mutable deux fois dans le même appel → **erreur**.

Simplification assumée vs Rust : les emprunts sont vérifiés à l'échelle de
l'appel (pas d'inférence de *lifetimes*), le déréférencement est automatique
(pas de `*`), et `print` inspecte ses arguments sans en prendre la propriété.

## Le langage

```zix
// Variables (type inféré)
var a = 12;
var b = a + 5 * 2;      // précédence respectée : 12 + (5*2)

// Fonctions : paramètres typés (style Go) + type de retour optionnel
func add(x int, y int) int {
    return x + y;
}

// Conditionnelles
if a > b {
    print("grand");
} else {
    print("petit");
}

// Boucles, indexation, len, push
var nombres = [10, 20, 30];

// while : condition générale
var i = 0;
var somme = 0;
while i < len(nombres) {
    somme = somme + nombres[i];
    i = i + 1;
}

// for : parcours direct (plus lisible)
var total = 0;
for n in nombres {
    total = total + n;
}

var nombres2 = push(nombres, 40);   // nouveau tableau avec 40 ajouté

// Structures : regrouper des données nommées
struct Token { kind, valeur }
var t = Token { kind: "INT", valeur: "42" };
print(t.kind);          // INT
t.kind = "FLOAT";       // modification d'un champ

// Énumérations : constantes nommées
enum TokenKind { INT, PLUS }
print(TokenKind.PLUS);  // PLUS

// Maps (dictionnaires)
var m = map();
put(m, "var", "VAR");
print(get(m, "var"));   // VAR

// Découpe + comparaison de chaînes + logique
print(slice("compilateur", 0, 4));      // comp
if "7" >= "0" && "7" <= "9" { print("chiffre"); }

// Lecture de fichier
var contenu = read_file("notes.txt");
```

Types : `int`, `float`, `string`, `bool`, `array`, `func`, structures (`struct`), énums (`enum`), maps.
Scripting : flottants (`3.14`), fonctions anonymes (`func(x) { }`), gestion d'erreurs (`try { } catch e { }`), modules (`import "fichier.zix";`), shebang (`#!/usr/bin/env zix`).
Opérateurs : `+ - * / %`, comparaisons `== != < > <= >=`, logiques `&& ||`, unaires `- !`, indexation `x[i]`, accès champ `x.c`.
Builtins : `print`, `len`, `push`, `slice`, `map`/`put`/`get`/`has`/`keys`.
Bibliothèque de scripting : `str`, `int`, `upper`, `lower`, `trim`, `split`, `join`,
`contains`, `replace`, `read_file`, `read_lines`, `write_file`, `input`, `cli_args`,
`abs`, `min`, `max`, `range`, `reverse`, `sort`, `repeat`, `ord`, `chr`,
`sqrt`, `pow`, `floor`, `ceil`, `round`, `random`, `random_int`, `now`, `getenv`,
`exit`, `format`, `json_parse`, `json_str`, `exists`, `list_dir`, `match`,
`find_all`, `http_get`.
Contrôle : `if`/`else`, `switch`/`case`/`default` (plusieurs valeurs par case, sans fallthrough).
Boucles : `while <cond> { ... }`, `for <var> in <tableau|chaîne> { ... }`, avec `break` / `continue`.

## Documentation

Le **guide de référence du langage** : [`docs/LANGUAGE.md`](docs/LANGUAGE.md).
Coloration syntaxique pour VS Code : [`editors/vscode/`](editors/vscode/).

## Installation

```bash
make install          # construit `zix` et l'installe dans ~/.local/bin
#   ou manuellement :
go build -o zix . && cp zix ~/.local/bin/
```

Assure-toi que le dossier d'installation est dans ton `PATH`, puis :

```bash
zix script.zix   # exécute un script   ·   zix   # REPL
```

## Utilisation

En outil : construire le binaire une fois, puis l'utiliser comme un interpréteur
de scripts.

```bash
go build -o zix .          # construit l'exécutable
./zix examples/script.zix  # exécute un script
./zix                      # REPL interactif (Ctrl-D pour quitter)
./zix -fmt examples/demo.zix  # reformate le source
```

Exemples via `go run` :

```bash
go run . examples/scripting.zix   # floats, try/catch, import (modules)
go run . examples/script.zix      # script utilitaire (fichiers, chaînes, maps)
go run . examples/demo.zix        # exécute le programme
go run . examples/loops.zix       # boucles, indexation, len, push
go run . examples/structs.zix     # structures (struct)
go run . examples/features.zix    # énums, maps, slice, logique
go run . examples/mini_lexer.zix  # un lexer écrit EN ZIX
go run . examples/borrows.zix     # emprunts ref et ref mut
go run . -drops examples/drops.zix # trace la libération déterministe (drop)
go run . -vm examples/vm.zix       # exécute via le backend compilé (VM)
go run . -bytecode examples/vm.zix # affiche le bytecode généré
go run . -go bench/fib.zix          # transpile en Go (affiche le source)
go run . -c  bench/fib.zix          # transpile en C (affiche le source)
go run . -build examples/showcase.zix        # exécutable natif via Go
go run . -build -c examples/showcase.zix     # exécutable natif via gcc
go run . examples/ownership.zix   # montre une erreur de déplacement
go run . -tokens examples/code.zix # affiche le flux de tokens
go run . -ast    examples/code.zix # affiche l'AST
go run . -check  examples/code.zix # s'arrête après les analyses (types + ownership)
```

## Tests

```bash
go test ./...
```

## Backend compilé (bytecode + VM)

En plus de l'interpréteur, Zix dispose d'un **compilateur vers bytecode** et d'une
**machine virtuelle à pile** (`-vm`) qui couvrent **tout le langage** :
- portées de bloc, fonctions, récursion ;
- **closures** : une variable capturée vit dans une cellule partagée (capture
  par référence, variable fraîche à chaque tour de boucle) ;
- `try`/`catch` par déroulement de pile, avec la ligne de l'erreur (table
  position → ligne consultée seulement en cas d'erreur) ;
- `switch`, flottants, maps, `a[i] = v`, emprunts, toute la bibliothèque
  standard (déléguée à l'interpréteur : une seule implémentation).

Gain mesuré : ×1,5 à ×1,6 sur des micro-benchmarks (`fib`, boucles), **×2,3 à
×3,3** sur de vrais programmes (l'interpréteur auto-hébergé `zix.zix`).

```bash
go run . -bytecode examples/vm.zix   # voir les instructions générées
```

## Feuille de route vers l'auto-hébergement

Objectif à long terme : réécrire le compilateur de Zix **en Zix** (bootstrap).
Cela demande d'abord d'enrichir le langage. Priorité au design : **rester simple
et lisible**. État d'avancement des briques nécessaires :

| Brique                                                   | État           |
|----------------------------------------------------------|----------------|
| Boucles (`while`, `for ... in`)                          | ✅ fait         |
| Indexation (`x[i]`) + longueur (`len`)                   | ✅ fait         |
| Tableaux dynamiques (`push`)                             | ✅ fait         |
| Structures / records (`struct`)                          | ✅ fait         |
| Découpe de chaînes (`slice`) + comparaison + logique     | ✅ fait         |
| Maps / dictionnaires (`map`/`put`/`get`/`has`/`keys`)    | ✅ fait         |
| Énumérations (`enum Nom { ... }` → `Nom.MEMBRE`)         | ✅ fait         |
| Lecture de fichier (`read_file`)                         | ✅ fait         |
| Fonctions dans la VM (frames, `OpCall`/`OpReturn`)       | ✅ fait         |
| Fonctions anonymes (lambdas) + `switch`                  | ✅ fait         |

Les briques **langage** sont en place. Trois étapes concrètes de l'auto-hébergement
tournent déjà **en Zix** :

1. un **lexer** (`examples/mini_lexer.zix`) ;
2. un **parseur à descente récursive + évaluateur** d'expressions, avec
   précédence et parenthèses (`examples/selfhost_calc.zix`) ;
3. **l'interpréteur complet de Zix écrit en Zix** (`selfhost/zix.zix`,
   ~1300 lignes, validé par le checker et l'analyse d'ownership de Zix). Il
   couvre **tout le langage exécutable** : variables, affectations
   (`x =`, `a[i] =`, `p.f =`), `if`/`else if`, `while`, `for … in`,
   `break`/`continue`, `switch`, fonctions, **lambdas et closures**, récursion,
   `struct`, `enum`, maps, tableaux, `ref`/`ref mut`, `try`/`catch`, `raise`,
   `import`, flottants, chaînes avec échappements et toute la bibliothèque
   standard. Les messages d'erreur (avec numéro de ligne) sont identiques.

```bash
zix selfhost/zix.zix examples/showcase.zix   # Zix qui exécute du Zix
```

`TestSelfHosting` vérifie que **chaque exemple du dépôt** produit une sortie
**identique octet par octet** avec l'interpréteur natif et avec `zix.zix`.

**Le bootstrap est complet** : `zix.zix` contient aussi les analyses statiques
de Zix, écrites en Zix (`selfhost/check.zix`) — vérification des types et
analyse d'ownership (moves, emprunts, boucles, fusion des branches). Il refuse
un programme invalide avec **exactement les mêmes erreurs** que le Zix natif
(`TestSelfHostedDiagnostics`, corpus `selfhost/errors/`), vérifie **son propre
code source**, et peut **s'exécuter lui-même** :

```bash
zix selfhost/zix.zix -check selfhost/zix.zix              # OK: program is valid.
zix selfhost/zix.zix selfhost/zix.zix selfhost/demo.zix   # Zix → Zix → Zix
zix -vm selfhost/zix.zix examples/showcase.zix            # sur la VM, 2 à 3× plus vite
```

Conception : un **résolveur statique** transforme chaque variable en
(profondeur, emplacement) dès l'analyse ; les portées sont des tableaux
`[parent, v1, v2…]` ; les opérations simples (`n < 2`, `n - 1`) sont fusionnées
en **super-instructions**. Surcoût mesuré par rapport à l'interpréteur natif :
**≈ 37× à 58×** (contre 125× à 180× pour la première version à base de maps).

### Zix se compile lui-même

`selfhost/gogen.zix` est le **compilateur Zix → Go écrit en Zix** : pour chaque
programme, il produit le même code Go que le compilateur natif, octet par octet
(`TestSelfHostedGoCodegen`, y compris pour `zix.zix` : 7 000 lignes de Go). Le
bootstrap atteint son **point fixe** (`TestCompilerFixpoint`) :

```bash
zix -build -dynamic -o zixc1 selfhost/zix.zix   # le Zix natif compile zix.zix
./zixc1 -go selfhost/zix.zix > gen1.go          # zix.zix compilé se compile lui-même
zix -build -o zixc2 gen1.go                     # ... ce qui donne zixc2
./zixc2 -go selfhost/zix.zix > gen2.go          # gen2.go == gen1.go : point fixe
```

`zix.zix` tourne aussi compilé en C (`zix -build -c selfhost/zix.zix`), 15× plus
vite que sur l'interpréteur.

## Autres pistes

- Intervalles (`for i in 0..n`), inférence des types de retour.
- Libération récursive des éléments d'un tableau (drop en profondeur).

## Licence

Zix est distribué sous licence MIT : voir [LICENSE](LICENSE).

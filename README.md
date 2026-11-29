# Zix Compiler

Zix est un petit langage de programmation et son implémentation de référence,
écrits en Go. Objectif de design : **une syntaxe simple à lire comme Go, mais une
gestion mémoire sûre et sans ramasse-miettes comme Rust** (modèle d'*ownership*
avec déplacements, sans *lifetimes*).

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

## Quatre backends d'exécution

À partir du même AST (et des mêmes vérifications) :

| Backend | Comment | Vitesse (`fib(40)`) |
|---|---|---|
| **Interpréteur** (défaut) | parcourt l'AST | ~3× Python — **tout le langage** |
| **VM bytecode** (`-vm`) | compile en bytecode, exécute à la pile | **≈ Python** — **tout le langage** |
| **Transpileur Go** (`-go`) | émet du Go, compilé par `go build` | **= Go** — **tout le langage** |
| **Transpileur C** (`-c`) | émet du C, compilé par `gcc -O2` | **= C** — sous-ensemble numérique |

Mesures `fib(40)` : C 0,09 s · **Zix→C 0,09 s** · Rust 0,17 s · Go 0,29 s ·
**Zix→Go 0,36 s** · Zix interprété 36,8 s. Avec le backend C, un programme Zix
tourne **à la vitesse de C**.

## Modèle mémoire (ownership)

- Types **Copy** (`int`, `bool`) : copiés, réutilisables librement.
- Types **Move** (`string`, `array`) : un **unique propriétaire**. Les lier à une
  autre variable, les passer à une fonction utilisateur, les renvoyer ou les
  mettre dans un tableau **transfère la propriété** (« move ») — la source
  devient invalide.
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
var s = "un buffer";   // string => Move
var t = s;             // propriété DÉPLACÉE de s vers t
print(t);              // OK
print(s);              // ERREUR : s a été déplacé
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
var contenu = read_file("code.hz");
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
go run . -go bench/fib.zix          # transpile en Go (backend natif)
go run . -c  bench/fib.zix          # transpile en C (vitesse de C)
# puis : go run . -c prog.zix > prog.c && gcc -O2 prog.c -o prog && ./prog
go run . examples/ownership.zix   # montre une erreur de déplacement
go run . -tokens code.hz          # affiche le flux de tokens
go run . -ast    code.hz          # affiche l'AST
go run . -check  code.hz          # s'arrête après les analyses (types + ownership)
```

## Tests

```bash
go test ./...
```

## Backend compilé (bytecode + VM)

En plus de l'interpréteur, Zix dispose d'un **compilateur vers bytecode** et d'une
**machine virtuelle à pile** (`-vm`). Les deux backends produisent la même sortie.
Première version : gère les expressions, les variables globales, `if/else` (via
sauts), les tableaux, les chaînes et `print`. **Les fonctions sont l'incrément
suivant** (frames d'appel, variables locales) ; en attendant, l'interpréteur
reste le backend par défaut et les gère.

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

Conception : un **résolveur statique** transforme chaque variable en
(profondeur, emplacement) dès l'analyse ; les portées sont des tableaux
`[parent, v1, v2…]` ; les opérations simples (`n < 2`, `n - 1`) sont fusionnées
en **super-instructions**. Surcoût mesuré par rapport à l'interpréteur natif :
**≈ 37× à 58×** (contre 125× à 180× pour la première version à base de maps).

Reste pour le bootstrap complet : porter le checker et l'analyse d'ownership en
Zix (aujourd'hui `zix.zix` exécute des programmes déjà validés par le Zix natif).

## Autres pistes

- Intervalles (`for i in 0..n`), inférence des types de retour.
- Libération récursive des éléments d'un tableau (drop en profondeur).

# Notes de version — Zix

## v1.10.0 — 2026-11-30

Rendre Zix plus utilisable au quotidien.

- **Méthodes** : `x.f(a)` est l'appel `f(x, a)` (syntaxe d'appel uniforme), avec
  les fonctions de l'utilisateur comme avec les builtins
  (`"zix".upper()`, `liste.sort().len()`).
- **Modules avec espace de noms** : `import "geo.zix" as geo;` puis
  `geo.aire(2.0)` ; les noms du module ne collisionnent plus avec ceux du
  programme.
- **Bibliothèque** : `exec(cmd)`, `date(ts)`, `sleep(ms)`.
- Les cinq moteurs (interpréteur, VM, Go, C, `zix.zix`) donnent la même
  sortie ; les nouveautés sont dans le banc d'essai `selfhost/full.zix`.
- **README corrigée** : la mémoire est gérée par un ramasse-miettes ; l'analyse
  d'ownership est une vérification partielle à la compilation, pas la gestion
  mémoire sans ramasse-miettes de Rust.

---

## v1.9.0 — 2026-11-30

Tout est complet : les quatre backends couvrent tout le langage, et Zix se
compile lui-même.

### Zix se compile lui-même

- `selfhost/gogen.zix` : le compilateur Zix → Go écrit en Zix. Il produit le
  même code Go que le compilateur natif, octet par octet, pour chaque
  programme — y compris `zix.zix` (`TestSelfHostedGoCodegen`).
- **Point fixe du bootstrap** (`TestCompilerFixpoint`) : `zix.zix` compilé par
  le Zix natif se recompile ; le résultat, compilé à son tour, reproduit
  exactement le même code.

### Transpileurs Go et C complets

- Mode **dynamique** (tout le langage : closures, `try`, maps, structs,
  flottants, bibliothèque standard) et mode **typé** (vitesse native) choisi
  seulement quand on peut prouver qu'il est exact.
- Go : runtime `zrt` (partage la sémantique de l'interpréteur).
- C : runtime autonome `zrt.c` (valeurs Zix, ramasse-miettes conservatif,
  `setjmp`/`longjmp`, ~50 builtins réécrits avec les mêmes messages, format des
  flottants identique à Go) ; code en forme normale A pour garder l'ordre
  d'évaluation de Zix.
- `zix -build` (via Go, runtime embarqué dans `zix`) et `zix -build -c` (via
  gcc) produisent des exécutables autonomes ; `-dynamic` force le mode dynamique.
- `TestGoBackendParity`, `TestCBackendParity` : chaque exemple, compilé, donne
  exactement la sortie de l'interpréteur ; `zix.zix` compilé en Go ou en C
  s'exécute et se vérifie lui-même. Gain sur `fib(30)` : ×6 (Go dynamique),
  ×15 (C dynamique), ×45 (C typé) par rapport à l'interpréteur.
- Le transpileur Go précédent ne traduisait correctement que 5 programmes sur
  16 (sorties différentes, Go invalide, refus) — la README annonçait à tort
  « tout le langage ».

### Erreurs de syntaxe identiques

- Le parseur natif signale la **première** erreur de syntaxe (les suivantes
  n'étaient que des cascades trompeuses).
- `zix.zix` donne exactement la même (texte, ligne) et refuse exactement les
  mêmes programmes : corpus de 42 erreurs de syntaxe (`selfhost/errors/s_*`).

### Corrections

- **Ownership** : un move dans une branche qui se termine par `return` était
  signalé à tort après le `if` / `switch` (retour anticipé). `break` / `continue`
  restent traités comme avant (la variable est réellement déplacée).
- Message du parseur resté en français (`nombre flottant invalide`).

---

## v1.8.0 — 2026-11-30

### Bootstrap complet

- **Les analyses statiques de Zix sont écrites en Zix** (`selfhost/check.zix`) :
  vérification des types et analyse d'ownership, traduites fonction par
  fonction des versions natives. `zix.zix` refuse un programme invalide avec
  exactement les mêmes erreurs (texte, ordre, lignes) que le Zix natif.
- `zix.zix` **valide son propre code source** et **s'exécute lui-même**
  (Zix → zix.zix → zix.zix → programme), avec une sortie identique.
- Nouveaux tests : `TestSelfHostedDiagnostics` (corpus `selfhost/errors/`, qui
  couvre chaque message d'erreur), `TestBootstrap`. Vérifiés par mutation : une
  règle désactivée fait échouer le test.

### VM mise à niveau : tout le langage

- Closures (capture par référence via des cellules, variable fraîche à chaque
  tour de boucle), lambdas, fonctions locales récursives.
- `try`/`catch` par déroulement de pile, erreurs situées par ligne (table
  position → ligne, sans coût à l'exécution).
- `switch`, flottants, `a[i] = v`, lecture `m["k"]`, emprunts passés à des
  paramètres non typés, et **toute la bibliothèque standard**.
- Opérateurs et builtins **partagés avec l'interpréteur** (une seule
  implémentation) : `TestVMParity` vérifie des sorties identiques sur chaque
  exemple ; `zix.zix` tourne sur la VM.
- Gain : ×1,5 à ×1,6 sur micro-benchmarks, ×2,3 à ×3,3 sur de vrais programmes.

### Corrections

- **`push`** : écrire dans le nouveau tableau modifiait aussi l'ancien
  (introduit par l'optimisation O(1) de la v1.7) — copie à l'écriture du
  préfixe partagé.
- **Chaînes non ASCII** : `s[i]` et `len(s)` reconvertissaient toute la chaîne
  à chaque appel (lexer quadratique sur un source accentué ; la vérification de
  `zix.zix` par lui-même passe de 19 s à 0,44 s).
- **Flottants négatifs** : `-2.5` était refusé (checker et exécution) ;
  `abs` accepte les flottants.
- **VM** : pas de portée de bloc (`var` dans un `if` écrasait la variable
  extérieure) ; `a < b` évaluait `b` avant `a` ; champs de struct évalués dans
  l'ordre de déclaration ; booléens et `null` distincts de ceux des builtins.
- `-cpuprofile` produisait un profil vide pour les programmes appelant `exit()`.

---

## v1.7.0 — 2026-11-29

### Auto-hébergement complet (exécution)

- **`selfhost/zix.zix` couvre tout le langage exécutable** : `for … in`,
  `break`/`continue`, `switch`, lambdas et closures, `struct`, `enum`, maps,
  tableaux, affectations indexées et de champ, `ref`/`ref mut`, `try`/`catch`,
  `raise`, `import`, flottants, échappements, toute la bibliothèque standard.
- **Équivalence vérifiée** : `TestSelfHosting` exécute chaque exemple du dépôt
  et `selfhost/full.zix` (cas limites : closures à état, erreurs avec ligne,
  relance d'erreur, `break` dans un `switch`…) — sortie identique octet par
  octet, messages d'erreur compris.
- **Optimisé** : résolveur statique (variables → profondeur/emplacement),
  portées en tableaux, super-instructions. Surcoût vs natif : 180× → 58×
  (`fib`), 125× → 37× (boucles).

### Langage

- `type_of(x)` (réflexion) et `raise(msg)` (lever une erreur rattrapable).
- Lecture indexée des maps : `m["clé"]`.
- Champs de struct typés et virgule finale : `struct P { x int, y int, }`
  (la documentation montrait déjà cette syntaxe, qui était refusée).

### Performances de l'interpréteur (profitent à tout programme)

- `push` en **O(1) amorti** (recopiait tout le tableau : construire une liste
  était quadratique) — aussi dans la VM.
- `s[i]`, `len(s)`, `slice(s, …)` en **O(1)** pour les chaînes ASCII
  (convertissaient toute la chaîne en runes à chaque appel).
- `switch` : table de sauts (O(1)) quand les `case` sont des littéraux.
- Cache en ligne des variables globales ; index haché des grandes portées.
- Suivi des lignes d'erreur sans coût sur le chemin chaud ; `declaresVars`
  mémoïsé ; `inlineCap` réglé à 2 (mesuré en A/B).
- Nouvelle option `-cpuprofile` pour profiler un programme Zix.

### Corrections

- **Boucle infinie / closures corrompues** : une closure créée dans un `switch`
  ou un `try` capturait une portée recyclée par le pool d'environnements.
- **Faux positif d'ownership** : les branches d'un `switch` étaient analysées
  en séquence (un move dans un `case` invalidait la variable dans les autres).

---

## v1.6.0 — 2026-11-29

### Auto-hébergement : Zix exécute Zix

- **`selfhost/zix.zix`** : un interpréteur de Zix écrit en Zix (lexer, parseur
  à descente récursive, AST en tableaux parallèles, évaluateur avec pile de
  portées, fonctions, récursion). Sortie identique à l'interpréteur natif sur
  `selfhost/demo.zix` (test `TestSelfHosting`).

### Langage

- **`else if`** (chaînage de conditions).
- **Affectation indexée** `a[i] = v` (tableaux) et `m["k"] = v` (maps).

### Corrections

- `exit()` vidait le processus avant d'afficher la sortie en attente : les
  derniers `print` (souvent le message d'erreur) étaient perdus.

---

## v1.5.0 — 2026-11-29

« Toutes les pistes » : qualité, diffusion, puissance, et un pas vers
l'auto-hébergement.

### Nouveautés

- **Erreurs d'exécution avec numéro de ligne** (`line 7: index out of bounds…`).
- **`switch` / `case` / `default`** : plusieurs valeurs par branche
  (`case 1, 2, 3 { … }`), pas de fallthrough (sémantique à la Go).
- **Bibliothèque standard** élargie :
  - système de fichiers : `exists`, `list_dir`
  - expressions régulières : `match`, `find_all`
  - réseau : `http_get`
- **Documentation du langage** : `docs/LANGUAGE.md` (guide de référence complet).
- **Extension VS Code** : `editors/vscode/` (coloration syntaxique).
- **Installation** : `make install` (construit et installe le binaire `zix`).
- **Auto-hébergement, 2ᵉ marche** : un **parseur à descente récursive +
  évaluateur** d'expressions, écrit entièrement en Zix
  (`examples/selfhost_calc.zix`).

```zix
switch feu {
    case "rouge" { print("stop"); }
    case "orange", "jaune" { print("ralentir"); }
    default { print("passe"); }
}
print(find_all("[0-9]+", "3 chats, 12 chiens"));   // [3, 12]
```

---

## v1.4.0 — 2026-11-29

Gros lot « vrai outil » : bibliothèque standard étendue, fonctions anonymes,
shebang, formateur.

### Nouveautés

- **Shebang** : une première ligne `#!/usr/bin/env zix` est ignorée → scripts
  exécutables (`chmod +x script.zix && ./script.zix`).
- **Séquences d'échappement** dans les chaînes : `\"`, `\n`, `\t`, `\r`, `\\`.
- **Fonctions anonymes / lambdas** : `func(x int) int { return x*2; }` comme
  valeur, paramètres non typés autorisés → fonctions d'ordre supérieur
  (`map`/`filter`/`sort` écrits en Zix).
- **Bibliothèque standard** (interpréteur) :
  - maths : `sqrt`, `pow`, `floor`, `ceil`, `round`, `random`, `random_int`
  - système : `now`, `getenv`, `exit`, `format("{} {}", …)`
  - **JSON** : `json_parse(s)`, `json_str(x)`
- **Formateur** : `zix -fmt script.zix` reformate le source.

```zix
#!/usr/bin/env zix
var data = json_parse(read_file("config.json"));
var pairs = keep(func(n int) bool { return n % 2 == 0; }, range(10));
print(format("{} éléments", len(pairs)));
```

Fonctionnalités gérées par l'interpréteur (backend de scripting).

---

## v1.3.0 — 2026-11-29

Trois gros ajouts pour un vrai langage de scripting : **nombres à virgule**,
**gestion d'erreurs** et **modules**.

### Nouveautés

- **Flottants** (`float`) : littéraux `3.14`, arithmétique mixte int/float (un
  flottant promeut le résultat), comparaisons, conversions `float(x)` et
  `int(f)` (troncature). `7/2` reste 3 (entier), `7.0/2` donne 3.5.
- **Gestion d'erreurs** : `try { ... } catch e { ... }` — une erreur d'exécution
  (conversion ratée, indice hors limites, fichier absent…) est rattrapée, son
  message lié à `e`, et le script continue.
- **Modules** : `import "fichier.zix";` insère les déclarations du fichier
  (fonctions, structures…), résolu récursivement et dédupliqué au chargement.

```zix
import "mathlib.zix";
var aire = 3.14 * r * r;
try { n = int(ligne); } catch err { print("ignore:", err); }
```

Exemple complet : `examples/scripting.zix`. Ces fonctionnalités sont gérées par
l'interpréteur (backend de scripting).

---

## v1.2.0 — 2026-11-29

Suite de la boîte à outils de scripting : **arguments CLI** et builtins
nombres/collections.

- `cli_args()` : les arguments passés au script (`zix script.zix a b c`).
- Nombres : `abs`, `min`, `max` (variadiques), `range(n)` / `range(a,b)`.
- Collections : `reverse` (tableau/chaîne), `sort` (entiers ou chaînes),
  `repeat(s, n)`, `ord(c)`, `chr(n)`.

Tous gérés par l'interpréteur (backend de scripting par défaut).

---

## v1.1.0 — 2026-11-29

Cap « langage de scripting utilisable » : bibliothèque standard, opérateur modulo
et **REPL** interactif.

### Nouveautés

- **Opérateur modulo** `%` (interpréteur, VM, transpileurs Go/C).
- **Bibliothèque de scripting** (builtins de l'interpréteur) :
  - conversions : `str(x)`, `int(s)`
  - chaînes : `upper`, `lower`, `trim`, `split`, `join`, `contains`, `replace`
  - I/O : `read_lines`, `write_file`, `input` (stdin), `read_file`
- **REPL** : lancer `zix` sans fichier ouvre une session interactive (variables et
  fonctions persistent entre les lignes, les expressions affichent leur valeur).
- Correction du type-checker : `chaîne + <inconnu>` reste une concaténation (plus
  de faux positif avec un résultat de builtin).

```bash
zix script.zix   # exécute un script
zix              # REPL
```

Exemple : `examples/script.zix` (compte les mots d'une phrase, fichiers, maps).
Les nouveaux builtins sont pour l'instant gérés par l'interpréteur (backend par
défaut du scripting).

---

## v1.0.0 — 2026-11-29

**La VM bytecode couvre désormais tout le langage** (ajout des emprunts
`ref`/`ref mut`). Les **6 exemples** tournent sur la VM avec une sortie identique
à l'interpréteur.

- Emprunts dans la VM : opcodes `OpGetLocalPtr` / `OpGetGlobalPtr` / `OpDeref` /
  `OpSetPtr` et objet `Pointer` (pointe vers la case globale ou locale sur la
  pile) ; lecture déréférencée, écriture write-through.

### Récapitulatif — un langage, quatre backends

À partir du même AST (et des mêmes vérifications types + ownership) :

| Backend | Vitesse | Couverture |
|---|---|---|
| Interpréteur (défaut) | ~3× Python | **tout le langage** |
| VM bytecode (`-vm`) | **≈ Python** | **tout le langage** |
| Transpileur Go (`-go`) | = Go | **tout le langage** |
| Transpileur C (`-c`) | = C | sous-ensemble numérique |

Modèle mémoire façon Rust (ownership, emprunts, drop déterministe) vérifié à la
compilation. Le lexer écrit en Zix tourne sur les quatre backends.

---

## v0.9.5 — 2026-11-29

La VM bytecode gère les **maps** (opcodes OpMap / OpMapPut / OpMapGet / OpMapHas
/ OpMapKeys ; len sur une map). L'ordre d'insertion des clés est préservé, comme
l'interpréteur.

La VM couvre désormais **tout le langage sauf les emprunts** (`ref`/`ref mut`).
**5 des 6 exemples** (demo, loops, structs, features, mini_lexer) tournent sur la
VM avec une sortie identique à l'interpréteur ; seul `borrows.zix` (paramètres
référence) reste au tree-walker.

---

## v0.9.4 — 2026-11-29

La VM bytecode gère les **structures**, les **énums**, les **opérateurs logiques**
(&& / ||, court-circuit) et la comparaison de chaînes.

- Opcodes OpStruct / OpGetField / OpSetField ; un accès Nom.MEMBRE devient la
  chaîne "MEMBRE".
- && / || compilés avec court-circuit (sauts) ; comparaison lexicographique des
  chaînes.
- **Jalon** : examples/mini_lexer.zix (le lexer écrit en Zix) tourne désormais
  sur la VM bytecode, sortie identique à l'interpréteur.

Reste hors VM : maps et emprunts. Le tree-walker gère tout le langage.

---

## v0.9.3 — 2026-11-29

La VM gère `push` et `slice` (opcodes `OpPush`, `OpSlice`). `examples/loops.zix`
tourne désormais entièrement sur la VM (push, for-in, index, len, concat) avec
une sortie identique à l'interpréteur. Reste hors VM : structs, maps, énums,
emprunts.

---

## v0.9.2 — 2026-11-29

La VM bytecode gère **`for … in`**, l'**indexation `x[i]`** et **`len`**.

- Nouveaux opcodes `OpIndex` et `OpLen`. `for v in it` est désucré en boucle
  indexée (`$idx < len($iter)` ; `v = $iter[$idx]` ; `$idx++`), avec
  `break`/`continue` corrects.
- Index de tableau et de chaîne (caractère), `len` sur tableau/chaîne.

Parité de sortie avec l'interpréteur vérifiée. Couverture VM : expressions,
variables, `if/else`, `while`, `for … in`, `break`/`continue`, index, `len`,
tableaux, `print`, fonctions/récursivité. Reste hors VM : `push`/`slice`,
structs, maps, énums, emprunts.

---

## v0.9.1 — 2026-11-29

La **VM bytecode gère les boucles** : `while`, `break`, `continue` (via sauts ;
aucun nouvel opcode). Parité de sortie avec l'interpréteur.

Sur une boucle de 1 M itérations, **la VM égale Python** (~0,05 s chacun), soit
2× le tree-walker. Couverture VM : expressions, variables, `if/else`, **`while`**,
**`break`/`continue`**, tableaux, `print`, fonctions/récursivité. Reste hors VM :
`for … in`, structs, maps, énums, emprunts.

---

## v0.9.0 — 2026-11-29

**La VM bytecode gère les fonctions** — et atteint le niveau de Python.

- Table des symboles à portées (globales/locales), scopes de compilation, et
  **fonctions** : `OpCall` / `OpReturn`, variables locales (`OpGetLocal` /
  `OpSetLocal`), frames d'appel. La récursivité fonctionne.
- VM optimisée : cache de petits entiers + **recyclage des frames** (zéro
  allocation par appel).

### Zix VM vs Python 3.12 (fib)

| | fib(30) | fib(32) |
|---|---|---|
| **Zix VM** (`-vm`) | **~0,09 s** | **~0,28 s** |
| Python 3.12 | ~0,06 s | ~0,17 s |
| Zix tree-walker | ~0,17 s | ~0,52 s |

La VM est **~1,5× Python** (même ordre de grandeur) et **2× le tree-walker**.
Parité de sortie vérifiée avec l'interpréteur.

Couverture VM : expressions, variables globales/locales, `if/else`, tableaux,
`print`, **fonctions/récursivité**. Pas encore : `while`/`for`, structs, maps,
énums, emprunts, closures (erreur claire). Le tree-walker, lui, gère tout.

---

## v0.8.1 — 2026-11-29

Optimisation de l'interpréteur : **recyclage des environnements** (pool).

- Les appels de fonctions « sûres » (sans closure ni emprunt — déterminé
  statiquement, ex. `fib`) réutilisent leur `Environment` au lieu d'en allouer un
  à chaque appel. Résultat : `fib` passe de **242 849 à 90 allocations**, et
  **~1,9× plus rapide** (`fib(30)` : 0,29 → 0,17 s).
- Comparaison à CPython 3.12 (interpréteur vs interpréteur) : Zix est maintenant
  ~3× plus lent que Python (contre ~5× avant). L'écart tient à la nature
  tree-walking de Zix vs le bytecode de CPython. Détails dans `bench/README.md`.

---

## v0.8.0 — 2026-11-29

**Le transpileur Go couvre désormais tout le langage.** Dernière pièce : les
**emprunts** `ref` / `ref mut`.

- Paramètre `ref T` / `ref mut T` → pointeur Go `*T` ; lecture auto-déréférencée
  (`(*n)`) ; écriture via `ref mut` → `*n = v` ; `ref x` à l'appel → `&x`.

Tout programme Zix **valide** se transpile maintenant en Go et compile en binaire
natif : fonctions, variables, contrôle de flux, `break`/`continue`, chaînes,
tableaux, structures, énums, maps, **emprunts**. (Le transpileur C reste sur le
sous-ensemble numérique.)

Les 7 exemples valides se transpilent et compilent. Vérifié de bout en bout.

---

## v0.7.4 — 2026-11-29

Le **transpileur Go couvre maintenant presque tout le langage** (maps + énums).

- **Énumérations** : `Nom.MEMBRE` → la chaîne `"MEMBRE"`.
- **Maps** : `map()`, `put`, `get`, `has`, `keys`, `len` → un dictionnaire
  générique `zixMap[V]` émis en préambule, qui **préserve l'ordre d'insertion**
  (comme Zix, contrairement aux maps natives de Go). Type de valeur inféré du
  premier `put`.

Le transpileur Go gère désormais : fonctions, variables, `if`/`else`, `while`,
`for`, `break`/`continue`, arithmétique, comparaisons, logique, chaînes,
**tableaux, structures, énums, maps**. Seuls les **emprunts** (`ref`/`ref mut`)
restent à faire (erreur claire). Vérifié de bout en bout (compilation + exécution
du Go généré).

---

## v0.7.3 — 2026-11-29

Le **transpileur Go gère les structures** (`struct`).

- Déclaration `struct Nom { ... }` → `type Nom struct { ... }`, avec le **type de
  chaque champ inféré** depuis sa construction (ou `any` si alimenté par une
  variable). Construction, accès `x.c`, modification `x.c = v`, tableaux de
  structures, parcours `for`.
- **Jalon** : `examples/mini_lexer.zix` — le **lexer écrit en Zix** — se transpile
  en Go, **compile en binaire natif** et produit la même sortie que
  l'interpréteur. La voie vers l'auto-hébergement compilé en natif est ouverte.

Différence connue (cosmétique, comme les tableaux) : l'affichage d'une structure
entière suit le format Go (`{3 7}`) ; les champs et opérations sont identiques.

---

## v0.7.2 — 2026-11-29

Extension du **transpileur Go** (étape « couvrir tout le langage ») — il ajoute
l'inférence de types et couvre désormais :

- **Tableaux** : littéraux `[...]` → `[]T`, tableau vide typé via le premier
  `push`, index `x[i]`, `len`, `push` (→ `append`), `slice` (→ `x[a:b]`).
- **Chaînes** : concaténation `+`, index `s[i]` (chaîne d'un caractère), `slice`.
- **`for v in …`** → `for _, v := range …` (tableaux et chaînes).

Vérifié de bout en bout (le Go généré est compilé et exécuté). Différence connue :
l'affichage d'un **tableau entier** utilise l'espace (`[1 2 3]`) au lieu de la
virgule (`[1, 2, 3]`) — valeurs identiques, séparateur Go. Le transpileur C reste
sur le sous-ensemble numérique.

---

## v0.7.1 — 2026-11-29

- **`break` et `continue`** dans les boucles `while` et `for` (vérifiés :
  erreur si hors d'une boucle). Gérés par les trois backends exécutables
  (interpréteur, transpileur Go, transpileur C) avec une sortie identique.

---

## v0.7.0 — 2026-11-29

**Nouveau backend : transpileur Zix → C.** Objectif atteint — un programme Zix
peut désormais tourner **à la vitesse de C** (donc égaler, voire dépasser Rust/Go).

### Le backend C (`-c`)

```bash
go run . -c prog.zix > prog.c       # transpile en C
gcc -O2 prog.c -o prog && ./prog    # compile en natif
```

Émet du C typé (prototypes, inférence de types pour les déclarations et `print`).
Réutilise tout le front-end. Zix a maintenant **quatre backends** : interpréteur,
VM bytecode, transpileur Go, transpileur C.

### Résultat (`fib(40)`, ~331 M appels)

| | Temps | ns/appel |
|---|---|---|
| C `-O2` | 0,09 s | 0,30 |
| **Zix → C** (`gcc -O2`) | **0,09 s** | **0,30** |
| Rust `-O` | 0,17 s | 0,51 |
| Go | 0,29 s | 0,88 |
| Zix → Go | 0,36 s | 1,09 |
| Zix interprété | 36,8 s | ~111 |

→ **Zix→C est à égalité avec C** (et bat Rust et Go sur ce workload). Vérifié de
bout en bout (le C généré est compilé avec gcc et exécuté dans les tests).
`./bench/run.sh` affiche la ligne « Zix→C ».

### Portée (première version du backend C)

Comme le backend Go : fonctions, variables, `if`/`else`, `while`, arithmétique,
comparaisons, logique, `print` (int/bool/chaînes littérales). Pas encore :
structures, tableaux, maps, énums, emprunts, concaténation de chaînes.

---

## v0.6.1 — 2026-11-29

Troisième passe d'optimisation de l'interpréteur (toujours guidée par pprof).

- **Appel de fonction** : on cherche la fonction utilisateur avant les builtins
  (plus de hachage inutile) et on évalue les arguments directement dans la
  portée de l'appelé (−1 allocation par appel).
- **Littéraux mémoïsés dans l'AST** : une constante n'est plus reboxée à chaque
  évaluation (gros gain dans les boucles).

Résultat : `fib(30)` ~0,37 → **~0,30 s**, boucle 1 M ~0,14 → **~0,10 s**.
Cumulé depuis le départ : **~10× plus rapide**, ~5× moins d'allocations, mémoire
stable (~8 Mo). Écart avec le natif : ~1000× → **~110×**.

---

## v0.6.0 — 2026-11-29

**Nouveau backend : transpileur Zix → Go.** C'est le chemin vers la vitesse
**native** — un programme Zix transpilé puis compilé par `go build` tourne à la
vitesse de Go (donc proche de C/Rust), ce qu'aucun interpréteur ne peut atteindre.

### Le backend natif (`-go`)

```bash
go run . -go prog.zix > prog.go     # transpile en Go
go build prog.go && ./prog          # compile en natif et exécute
```

Réutilise tout le front-end (lexer, parser, checker, ownership). Le même AST
nourrit désormais **trois backends** : interpréteur, VM bytecode, transpileur.

### Résultat (`fib(35)`, ~29,9 M appels)

| | Temps |
|---|---|
| Zix interprété | ~4,5 s |
| **Zix transpilé → Go** | **~0,04 s** |
| Go natif (réf) | ~0,04 s |
| C `-O2` (réf) | ~0,01 s |

→ **~110× plus rapide** que l'interpréteur, **à égalité avec Go natif** (temps ET
mémoire). Vérifié de bout en bout (le Go généré est compilé et exécuté dans les
tests). `./bench/run.sh` affiche la ligne « Zix→Go (natif) ».

### Portée (première version du transpileur)

Couvre : fonctions, variables, `if`/`else`, `while`, arithmétique, comparaisons,
logique `&&`/`||`, `print`, types `int`/`string`/`bool`. Pas encore : structures,
tableaux, maps, énums, emprunts, `for ... in` (erreur claire ; l'interpréteur,
lui, gère tout).

---

## v0.5.2 — 2026-11-29

Deuxième passe d'optimisation, **guidée par le profileur**. L'interpréteur est
désormais **~7–8× plus rapide** que le point de départ.

### Optimisations

- **Environnement en slices + stockage inline** (fin de la map par portée) :
  plus de hachage ni d'allocation de map à chaque appel de fonction.
- **`ReturnValue` réutilisé** : une allocation de moins par `return`.
- Suivi des déplacements/drops effectué uniquement sous `-drops`.

### Résultat (fib(30), ~2,69 M appels)

| | Temps | ns/appel | Écart vs C/Go/Rust |
|---|---|---|---|
| Interpréteur de départ | ~2,9 s | ~1082 | ~1000× |
| **Maintenant** | **~0,37 s** | **~137** | **~140×** |

Mémoire stable (~8 Mo) ; ~2,5× moins d'allocations. Détails et méthode dans
`bench/README.md`. Un interpréteur reste plus lent que du natif — pour l'égaler,
il faudra un backend de génération de code (VM complète, puis transpileur
Zix→Go/C).

---

## v0.5.1 — 2026-11-29

Optimisation de l'interpréteur : **~1,6× plus rapide, sans régression mémoire.**

- Cache des petits entiers (`-256..4096`) — moins d'allocations sur l'arithmétique.
- Map `moved` allouée paresseusement (une allocation de moins par portée).
- Suivi de l'ordre des drops uniquement sous `-drops` (chemin chaud allégé).
- Les `if`/`while` sans déclaration n'allouent plus de portée fille par tour.

Mesures : `fib(30)` 3,0 → 1,9 s ; boucle 1 M 0,66 → 0,40 s.

**Note honnête :** un interpréteur ne peut pas égaler du natif compilé
(C/Rust/Go). Pour aller plus loin : finir la VM bytecode (fonctions + locaux,
~10–50×), puis générer du code natif (transpiler vers Go/C ou LLVM) pour
atteindre la vitesse native. Détails et chiffres dans `bench/README.md`.

---

## v0.5.0 — 2026-11-29

Messages du compilateur passés en **anglais**, et première campagne de
**benchmarks** pour guider l'optimisation.

### Ce que Zix sait faire aujourd'hui (au 2026-11-29)

- **Valeurs** : entiers, chaînes, booléens, tableaux, structures (`struct`),
  énumérations (`enum`), maps.
- **Variables** : `var x = ...` (type inféré), affectation `x = ...`,
  affectation de champ `x.c = ...`.
- **Fonctions** : paramètres typés, type de retour, récursivité, closures.
- **Contrôle** : `if` / `else`, `while`, `for <v> in <tableau|chaîne>`.
- **Opérateurs** : `+ - * /`, comparaisons `== != < > <= >=` (nombres et
  chaînes), logiques `&& ||` (court-circuit), unaires `- !`, indexation `x[i]`,
  accès champ `x.c`.
- **Builtins** : `print`, `len`, `push`, `slice`, `map`/`put`/`get`/`has`/`keys`,
  `read_file`.
- **Sûreté mémoire façon Rust** : ownership + déplacements, emprunts
  `ref`/`ref mut`, libération déterministe (`-drops`) — sans ramasse-miettes.
- **Deux backends** : interpréteur (complet, par défaut) et compilateur
  bytecode + VM (`-vm`, cœur du langage ; fonctions à venir).
- **Outils CLI** : `-tokens`, `-ast`, `-check`, `-bytecode`, `-drops`, `-vm`.
- **Jalon** : un **lexer écrit en Zix** fonctionne (`examples/mini_lexer.zix`).

### Messages en anglais

Tous les messages d'erreur (runtime, sémantique, ownership, syntaxe, VM) et la
sortie CLI sont désormais en anglais.

### Benchmarks (`bench/`)

Nouveau dossier `bench/` reproductible : `./bench/run.sh [N]` compare Zix à C, Go
et Rust sur `fib`.

| Langage          | fib(30) | ns/appel | RSS     |
|------------------|---------|----------|---------|
| C (`-O2`)        | <0,01 s | ~1,0     | ~1,5 Mo |
| Rust (`-O`)      | <0,01 s | ~1,7     | ~1,9 Mo |
| Go               | ~0,01 s | ~3,0     | ~1,8 Mo |
| **Zix** (interp) | ~2,9 s  | ~1082    | ~8–11 Mo |

Zix est ~360–1000× plus lent que du natif : c'est « l'impôt interpréteur ».
Cibles d'optimisation (détails dans `bench/README.md`) : finir la VM (accès par
index, plus de reparcours d'AST), cache des petits entiers, suppression de
l'allocation d'environnement par itération/bloc. Objectif : **plus rapide ET
moins consommateur**.

---

## v0.4.0 — 2026-11-28

Dernières briques **langage** vers l'auto-hébergement. Un **lexer écrit en Zix**
fonctionne désormais (`examples/mini_lexer.zix`).

### Nouveautés

- **Énumérations** : `enum Nom { A, B }` ; `Nom.A` vaut la chaîne `"A"`
  (constantes nommées, validées à la compilation).
- **Maps** (dictionnaires à clés chaînes) : `map()`, `put(m, k, v)`,
  `get(m, k)`, `has(m, k)`, `keys(m)` ; `len(m)` donne le nombre d'entrées.
- **Découpe** : `slice(x, début, fin)` pour chaînes et tableaux.
- **Comparaison de chaînes** : `< > <= >=` (lexicographique).
- **Opérateurs logiques** : `&&` et `||`, avec **court-circuit**.
- **Lecture de fichier** : `read_file(chemin)` renvoie le contenu en chaîne.

```zix
enum TokenKind { INT, PLUS }

var motsCles = map();
put(motsCles, "var", "VAR");

func est_chiffre(c string) bool {
    return c >= "0" && c <= "9";
}

var contenu = read_file("code.hz");
print(slice(contenu, 0, 10));
```

### Jalon : lexer en Zix

`examples/mini_lexer.zix` tokenise `"montant = 12 + solde * 3"` — écrit
entièrement en Zix (structs, enums, boucles, maps, logique). Les briques langage
nécessaires à l'auto-hébergement sont réunies.

### Notes

- Nouveautés gérées par l'interpréteur ; le backend VM les refuse proprement.
- Maps et structures sont des valeurs partagées (référence), non soumises au
  suivi de déplacement dans cette version.
- `read_file` lit depuis le disque (à utiliser en connaissance de cause).

---

## v0.3.0 — 2026-11-28

Ajout des **structures** — la brique la plus structurante vers l'auto-hébergement
(représenter un token, un nœud d'AST…). Priorité de design maintenue : simplicité.

### Nouveautés

- **Structures** : `struct Nom { champ1, champ2 }`.
  - Construction : `Nom { champ: valeur, ... }`
  - Accès : `x.champ`
  - Modification : `x.champ = valeur`
- Validation à la compilation : structure inconnue, champ manquant, champ inconnu.
- Les structures s'affichent entières : `Point{x: 3, y: 7}`.
- L'affectation est désormais **unifiée** : `x = v` et `x.champ = v` passent par le
  même chemin (prépare l'affectation indexée `arr[i] = v`).

```zix
struct Token { kind, valeur }

var liste = [
    Token { kind: "VAR", valeur: "x" },
    Token { kind: "INT", valeur: "10" }
];
for tok in liste {
    print(tok.kind, "->", tok.valeur);
}
```

### Notes

- Une structure doit être déclarée **avant** d'être utilisée (le parser doit
  connaître le nom du type pour lire un littéral `Nom { ... }`).
- Les structures sont des valeurs partagées (référence) : modifier un champ est
  visible partout. Elles ne sont pas soumises au suivi de déplacement dans cette
  version (simplification assumée).
- Gérées par l'interpréteur ; le backend VM les refuse proprement.

---

## v0.2.0 — 2026-11-28

Enrichissement du langage vers un usage général (première étape de la feuille de
route d'auto-hébergement). Priorité de design maintenue : **simplicité et
lisibilité**.

### Nouveautés

- **Boucles** : `while <cond> { ... }` et `for <var> in <tableau|chaîne> { ... }`
  (parcours direct des éléments d'un tableau ou des caractères d'une chaîne).
- **Indexation** : `x[i]` pour les tableaux et les chaînes (caractère à l'indice).
- **Builtin `len(x)`** : longueur d'une chaîne (en caractères) ou d'un tableau.
- **Builtin `push(tableau, valeur)`** : renvoie un nouveau tableau avec l'élément
  ajouté (tableaux dynamiques).

```zix
var nombres = [10, 20, 30, 40];
var i = 0;
var somme = 0;
while i < len(nombres) {
    somme = somme + nombres[i];
    i = i + 1;
}
print(somme);                 // 100

var carres = [];
var n = 1;
while n <= 5 {
    carres = push(carres, n * n);
    n = n + 1;
}
print(carres);                // [1, 4, 9, 16, 25]
```

### Ownership & boucles

- Nouvelle règle : **déplacer une variable extérieure dans une boucle est
  rejeté** à la compilation (elle serait réutilisée, use-after-move, à
  l'itération suivante). Les variables déclarées dans la boucle restent permises.

### Notes

- Les nouveautés sont gérées par l'interpréteur (backend par défaut). Le backend
  VM les refuse proprement pour l'instant.
- `len` / `push` empruntent leurs arguments (ne prennent pas la propriété).
- `push` ne modifie pas le tableau d'origine : il en renvoie un nouveau.

---

## v0.1.0 — 2026-11-28

Première version structurée de Zix : un langage de programmation et son
implémentation de référence en Go. Objectif de design : **une syntaxe simple à
lire comme Go, avec une gestion mémoire sûre et sans ramasse-miettes comme Rust**
(modèle d'*ownership* avec déplacements, sans *lifetimes*).

La chaîne de compilation est désormais **connectée de bout en bout**, avec deux
backends d'exécution qui partagent la même analyse amont :

```
                                              ┌─ Interpréteur (défaut)
source → Lexer → Parser → AST → TypeCheck → OwnershipCheck ─┤
                                              └─ Compilateur → bytecode → VM (-vm)
```

---

### Points forts

- **Modèle mémoire façon Rust** : ownership + déplacements, emprunts `ref` /
  `ref mut`, et libération déterministe (drop) — le tout sans ramasse-miettes.
- **Deux backends** produisant une sortie identique : un interpréteur
  tree-walking et un compilateur bytecode + machine virtuelle à pile.
- **Analyses séparées** : vérification de types et vérification d'ownership en
  deux passes distinctes, comme Rust.
- **Nomenclature simple** : mots-clés anglais style Go, emprunts en mots lisibles.

---

### Le langage

- Déclaration de variables à type inféré : `var x = 12;`
- Fonctions à paramètres typés + type de retour optionnel :
  `func add(x int, y int) int { return x + y; }`
- Conditionnelles `if` / `else`, récursivité, closures.
- Types : `int`, `string`, `bool`, `array`, `func`.
- Opérateurs : `+ - * /`, comparaisons `== != < > <= >=`, unaires `- !`.
- Builtin `print`, littéraux de tableaux, chaînes.
- Commentaires `//`.

```zix
var a = 12;
var b = a + 5 * 2;            // précédence respectée : 12 + (5*2)

func add(x int, y int) int {
    return x + y;
}

if a > b {
    print("grand");
} else {
    print("petit");
}

print(add(a, b));
print([1, 2, 3]);
```

---

### Gestion mémoire (ownership)

- Types **Copy** (`int`, `bool`) : copiés, réutilisables librement.
- Types **Move** (`string`, `array`) : un **unique propriétaire**. Les lier,
  les passer à une fonction, les renvoyer ou les mettre dans un tableau
  **transfère la propriété**.
- **Usage après déplacement = erreur de compilation** (avec la ligne du move).
- Réaffecter une variable déplacée la **réactive**.

```zix
var s = "buffer";
var t = s;      // propriété déplacée de s vers t
print(t);       // OK
print(s);       // ERREUR : s a été déplacé
```

#### Emprunts (`ref` / `ref mut`)

- `ref x` : emprunt **partagé** (lecture seule), plusieurs simultanés autorisés.
- `ref mut x` : emprunt **mutable** (exclusif), peut **modifier** la variable de
  l'appelant.

```zix
func incr(n ref mut int) { n = n + 1; }   // modifie l'appelant
func lire(s ref string)  { print(s); }    // lit sans prendre la propriété

var c = 0;
incr(ref mut c);
print(c);          // 1

var nom = "Zix";
lire(ref nom);
print(nom);        // OK : jamais déplacé
```

Règles vérifiées à la compilation : emprunter une variable déplacée, écrire via
un `ref` non mutable, passer `ref x` là où un `ref mut` est attendu, ou emprunter
`x` en mutable deux fois dans le même appel → **erreur**.

#### Libération déterministe (drop)

En fin de portée, les valeurs encore possédées sont libérées automatiquement,
dans l'ordre inverse de création — sans ramasse-miettes. Une valeur déplacée
n'est pas libérée deux fois. Visible avec `-drops` :

```
$ go run . -drops examples/drops.zix
...
[drop] y = donnee
[drop] b = second
[drop] a = premier
```

---

### Backend compilé (bytecode + VM)

- Nouveau **compilateur** AST → bytecode et **machine virtuelle à pile**
  (activés par `-vm`).
- Désassembleur intégré pour inspecter le code généré (`-bytecode`).
- Les deux backends produisent exactement la même sortie.

```bash
go run . -bytecode examples/vm.zix   # voir les instructions générées
go run . -vm       examples/vm.zix   # exécuter via la VM
```

**Couverture de la VM** : expressions, variables globales, affectation,
`if/else` (via sauts), tableaux, chaînes, `print`.

---

### Architecture (packages)

| Package     | Rôle                                                        |
|-------------|-------------------------------------------------------------|
| `token`     | Tokens et mots-clés.                                        |
| `lexer`     | Analyse lexicale (positions, commentaires `//`).           |
| `ast`       | Nœuds de l'arbre de syntaxe abstraite.                     |
| `parser`    | Analyse syntaxique (algorithme de Pratt).                  |
| `types`     | Système de types + table de symboles + Copy/Move.          |
| `checker`   | Analyse sémantique (portée, arité, types).                 |
| `ownership` | Analyse d'ownership (déplacements, emprunts).              |
| `object`    | Valeurs d'exécution + environnement.                       |
| `interp`    | Interpréteur tree-walking (backend par défaut).            |
| `code`      | Jeu d'instructions bytecode + encodage + désassembleur.    |
| `compiler`  | Compile l'AST en bytecode.                                 |
| `vm`        | Machine virtuelle à pile.                                  |

---

### Interface en ligne de commande

```bash
go run . <fichier.zix>            # exécute (interpréteur)
go run . -vm <fichier.zix>        # exécute via la VM
go run . -tokens <fichier.zix>    # affiche le flux de tokens
go run . -ast <fichier.zix>       # affiche l'AST
go run . -bytecode <fichier.zix>  # affiche le bytecode
go run . -check <fichier.zix>     # s'arrête après les analyses
go run . -drops <fichier.zix>     # trace les libérations (drop)
```

---

### Qualité

- Suite de tests couvrant le lexer, l'interpréteur, l'ownership et la VM.
- Parité de sortie vérifiée entre l'interpréteur et la VM.
- `go build`, `go vet` et `go test ./...` au vert.

---

### Limitations connues

- Le backend VM ne gère pas encore les **fonctions**, `return`, ni les
  **emprunts** (il renvoie une erreur claire) ; l'interpréteur, backend par
  défaut, les gère tous.
- Pas d'inférence du type de retour des fonctions (déclaré explicitement).
- Pas de boucles (`while` / `for`) ni d'indexation de tableaux (`arr[0]`).
- Les emprunts sont vérifiés à l'échelle de l'appel (pas de *lifetimes*) ; le
  déréférencement est automatique (pas de `*`).
- La libération (drop) des éléments d'un tableau n'est pas récursive.

---

### Prochaines étapes

- **Fonctions dans la VM** : frames d'appel, variables locales,
  `OpCall` / `OpReturn`.
- Boucles `while` / `for`, indexation de tableaux.
- Inférence du type de retour des fonctions.
- Drop récursif (en profondeur) des tableaux.

## v1.11.0

- Typage plus strict (types de retour, arguments, return, réaffectations) ; erreurs du checker avec numéro de ligne ; `push(a, x);` seul est signalé.
- Vraies méthodes `func (r Type) nom(...)`, choisies selon le type à l'exécution ; builtin `type_name`.
- Pile d'appels affichée pour une erreur non rattrapée ; dans un `catch`, le message n'a plus le préfixe `line N:`.
- Emprunts : ré-emprunt d'un paramètre `ref mut` ; erreur claire quand `ref` manque à l'appel.
- Bibliothèque : `path_join/base/dir/ext`, `mkdir`, `remove`, `date_format`, `parse_flags`, `starts_with`, `ends_with`, `is_dir`, `matches`, `json_pretty`.
- Paquets : `zix get <url>`, `zix.mod`, `import "nom" as m;`.
- Outils : serveur de langage `zix-lsp` et client VS Code ; documentation en anglais.
- Plans de conception : génériques/interfaces, concurrence, mémoire sans GC (`docs/design/`).

## v1.12.0

- Interfaces (satisfaction implicite, `implements`) et génériques `[T Contrainte]` : contraintes vérifiées à l'appel, `T` vérifié par le checker.
- Concurrence : `spawn`, `channel`, `send`, `recv`, `close`, `yield` ; ordonnancement coopératif et déterministe, identique sur les 5 moteurs (coroutines ucontext dans le backend C, GC compris) ; une valeur envoyée à une tâche est déplacée.
- Littéral `null` ; `select` sur plusieurs canaux ; canaux typés `channel[T]` / paramètres `chan[T]` (vérifiés par le checker et à l'exécution) ; backend C : piles de tâches de 8 Mo à la demande et débordement rattrapable.
- Vrai parallélisme : `parallel_map(tableau, f)` sur tous les cœurs (fils d'exécution pour l'interpréteur, la VM et Go ; processus pour C), résultat déterministe ; aucune course de données détectée (`-race`).

## v1.13.0

- Mode strict `-strict` : propriété unique pour toute valeur non copiable (struct, map, tableau, chaîne, closure), aucun partage observable ; copies implicites quand le type est inconnu ; `clone(x)` (copie profonde, 5 moteurs) ; récepteurs de méthode `ref` / `ref mut` (natif et zix.zix), empruntés automatiquement en mode strict. Étape M1 de la mémoire sans GC.

## v1.14.0

- Mémoire sans GC (étapes M2 + M3) : `zix -strict -nogc -build -c` produit un binaire C sans ramasse-miettes ; les libérations sont insérées à la compilation (fin de portée, réaffectation, temporaires, return/break/continue, variables déplacées vidées). Vérifié par AddressSanitizer sur 17 programmes (`TestNoGC`) ; test de charge : 1,6 Mo au lieu de 13 Mo, 2× plus rapide.

## v2.0.0

Changement majeur de sémantique : **propriété unique par défaut**.

- Mode strict par défaut sur tous les moteurs (natif et `selfhost/zix.zix`, dont le checker `check.zix` porte toutes les règles) ; `// zix:shared` ou `-shared` pour l'ancien mode partagé.
- **Ramasse-miettes supprimé du runtime C** : libérations insérées à la compilation ; une erreur rattrapée libère les valeurs en cours ; tâches, canaux, `select`, `parallel_map` sans fuite ; mode partagé géré par comptage de références (zix.zix compilé en C).
- Mesures (C, ancien GC → sans GC) : test de charge 0,16 s / 13 Mo → 0,08 s / 1,7 Mo ; concurrence 0,21 s / 14 Mo → 0,06 s / 2,2 Mo ; zix.zix -check zix.zix 0,09 s / 41 Mo → 0,05 s / 11 Mo ; fib(34) 0,06 s → 0,07 s.
- AddressSanitizer : 24 programmes sans accès invalide ni fuite (`TestNoGC`).
- Exemples portés (récepteurs `ref`/`ref mut`, `clone`).

## v2.1.0 (en cours)

- Cycles libérés dans le binaire C : détecteur synchrone (suppression d'essai, Bacon-Rajan), limité aux conteneurs dont le compteur baisse ; 100 000 cycles : 4,5 Mo au lieu de 276 Mo, ASan propre.
- Moins de copies implicites en mode strict : déplacement à la dernière utilisation, `s.f = push(s.f, x)` en place (20 000 ajouts : 1,71 s → 0 s), extraction lue seulement sans copie.
- Passage final du détecteur de cycles à la sortie ; `ZIX_LEAKS=1` affiche les objets encore vivants (contrôlé par `TestNoGC` : 0 sur les 27 programmes, sauf variables d'une tâche interrompue). Les tâches jamais lancées rendent leur fonction et leurs arguments ; le dernier message d'erreur est libéré.
- Extraction sans copie depuis une globale ou dans le code de premier niveau, quand aucun appel opaque (fonction, méthode, closure, ordonnanceur) ne suit tant que la variable existe ; identique dans `check.zix`.
- **Tableaux typés `array[T]`** (paramètres, retours, champs de struct, et nouvelle annotation `var t array[int] = []`) : éléments des littéraux, `push`, `t[i] = v`, affectations, appels et retours vérifiés ; `t[i]` et `for v in t` ont le type des éléments ; types des champs de struct vérifiés. En mode strict, un élément ou champ copiable n'est jamais copié et un tableau typé se déplace. Identique dans `zix.zix`/`check.zix` (`t_arrays.zix`). Pas encore de gain de vitesse : le backend C n'exploite pas les types.
- **Boucles natives dans le binaire C** : une boucle numérique est générée en C natif (`int64_t`, `double`, éléments et champs lus sans boîte, `range` sans tableau) et en code générique ; des préconditions vérifiées à l'entrée (types réels, homogénéité des tableaux mémorisée dans le runtime) choisissent la version, donc le résultat ne dépend jamais des annotations. Somme d'un tableau : 0,54 s → 0,04 s (Go : 0,04 s) ; tableau de structs : 0,17 s → 0,02 s ; crible : 0,24 s / 210 Mo → 0,19 s / 132 Mo. 10 boucles de `zix.zix` en profitent. `examples/boucles_natives.zix` couvre les cas limites (préconditions fausses, erreurs rattrapées, débordement, modification pendant le parcours).
- **Prêt pour les testeurs** : paramètres empruntés par défaut (une fonction qui ne fait que lire un paramètre l'emprunte ; l'appelant garde sa variable) ; chaînes copiables en mode strict ; `x += v`, `-=`, `*=`, `/=`, `%=`, `x++`, `x--` ; une seule erreur par déplacement (plus de cascade) et une indication adaptée à chaque sorte d'erreur d'ownership ; options acceptées après le fichier quand le programme n'est pas exécuté (`zix -build prog.zix -o prog`) ; `zix -version` ; `make dist` (binaires Linux, macOS, Windows) ; `TESTER.md` et modèles d'issue GitHub ; README avec démarrage rapide ; `code.hz` déplacé dans `examples/code.zix`.
- `zix -migrate` et indications dans les erreurs d'ownership strictes.
- La référence de test `examples/strict_errors/partage.out` est versionnée (elle était exclue par `*.out`).
- **Chaînes formatées** `f"Bonjour {nom}, {age + 1} ans"` (réécrites en concaténation de `str(…)` dès le lexer, identiques sur les cinq moteurs et dans `zix.zix`). Correction au passage d'un double `free` du runtime C : `str()` d'une chaîne renvoyait la chaîne sans la retenir.
- **Maps typées** `map[string, V]` : valeurs et lectures typées (`m[k]`, `get`, `put`, `keys` → `array[string]`), clés obligatoirement `string`, valeurs copiables lues sans copie ; natif et `check.zix` (`t_maps.zix`).
- Correction (mode strict) : déplacer une globale qu'une fonction relit la vidait pour cette fonction dans le binaire C ; une telle globale est désormais copiée.
- **Enums à données et `match`** : `enum Forme { Cercle(r float), Rect(l float, h float), Vide }`, constructeurs `Cercle(2.0)`, `match f { Cercle(r) => …, Rect(l, _) => …, _ => … }` avec vérification d'exhaustivité ; réécrits en structs et en `if` sur `type_name` dès le parseur (natif et `zix.zix`), donc identiques sur les cinq moteurs. Une struct sans champ est copiable en mode strict.
- **Option / Result** : `Some(v)` / `None`, `Ok(v)` / `Err(e)` avec `match`, `unwrap`, `unwrap_or`, `is_some`…, `parse_int`, `parse_float`, `lookup` ; prélude écrit en Zix, ajouté une fois par programme (au premier fichier qui en utilise un nom).
- Une fonction déclarée deux fois est refusée (« function f is already declared ») : l'interpréteur gardait la seconde, mais les compilations Go et C échouaient.
- **Emprunts d'éléments et de champs** : `ref t[i]`, `ref mut p.x`, `ref mut t[i].f` (l'élément est retiré sans copie pendant l'instruction puis remis à sa place ; le tableau ne sert pas ailleurs dans la même instruction).
- `match` avant la déclaration de son enum (ou enum importé) : déclarations relevées avant l'analyse. `parse_int` / `parse_float` n'utilisent plus `try` (nouveaux builtins `try_int` / `try_float`) : plus de cadres de nettoyage dans le binaire C.
- `zix -fmt` réécrit : il garde les commentaires, les lignes et la syntaxe écrite (`f"…"`, `match`, `+=`…) et ne normalise que l'indentation (4 espaces) et les espaces ; refuse tout formatage qui changerait les jetons. Le bouton « Formater » du playground ne prévient plus d'une perte de commentaires.
- Backend Go (`zix -build`) : le mode typé accepte `/` et `%` entiers (division par zéro vérifiée, même ligne et même pile que l'interpréteur) et `for i in range(…)` (boucle compteur, sans tableau). Boucle de 100 M tours : 2,98 s → 0,06 s ; avec `range` : 7,4 s et 4,6 Go → 0,08 s et 1,8 Mo.
- Playground : 20 nouveaux défis (30 au total), avec de nouveaux personnages ; ils couvrent while, fonctions, f"…", input, chaînes, structs et ref mut, enums et match, Option (lookup), Result (parse_int), tri, closures, split, try / catch, maps typées, nombres premiers, spawn et canaux, binaire. Rex reste le boss final.
- Playground : le curseur se place exactement sur le texte (le texte coloré était affiché en 0,92 em sous le textarea : décalage de plus en plus grand vers la fin des lignes ; gras, italique et ligatures neutralisés dans l'éditeur).
- Défis : chaque solution réussie est sauvegardée dans le navigateur (avec sa date), reste disponible après « Recommencer », se relit et se remet dans l'éditeur ; export / import de la progression en fichier JSON (fusion, rien de perdu) pour changer de navigateur.
- Défis : les personnages portent des prénoms togolais (Kossi, Kodjo, Abla, Kpatcha, Essowè, Yao…).

### Dernières modifications (1er – 3 décembre)

**Langage**

- **Structs génériques** : `struct Pile[T] { items array[T] }`, valeurs `Pile[int]{items: [1, 2]}`, méthodes `func (p Pile[T]) taille() int`, nombre d'arguments de type vérifié (natif et `check.zix`).
- **Retour obligatoire** : une fonction ou une lambda qui déclare un type de retour doit finir chaque chemin par `return`, `raise`, `exit` ou un `while true` sans `break` (un `if` / `else`, un `switch` avec `default`, un `try` / `catch` ou un `match` exhaustif dont toutes les branches le font comptent aussi). Sinon : `missing return: f must return int on every path`. Elle renvoyait `null` en silence (#2).
- **Profondeur d'appel** : au plus 16 384 appels imbriqués, programme principal compris, sur tous les moteurs (interpréteur, VM, Go typé et dynamique, C typé et dynamique). Au-delà, `stack overflow (too much recursion)` se rattrape avec `try`. L'interpréteur et le binaire Go mouraient d'une erreur fatale de Go, le binaire C plantait sur une lambda récursive, et la limite changeait selon le moteur et même selon la présence d'un `try` dans le fichier (#4, #5).
- **Piles d'erreur abrégées** : au-delà de 20 lignes, les 10 appels les plus profonds, `... (N more calls)`, puis les 10 plus externes (au lieu de 16 384 lignes), même format partout.
- **Entiers** : `json_parse` lit les nombres exactement (un entier qui tient dans un `int` n'est plus arrondi, un plus grand devient un `float` au lieu d'une valeur corrompue) ; `int(1e21)` est une erreur ; l'arithmétique entière boucle comme en Go (`9223372036854775807 + 1` vaut `-9223372036854775808`), de façon identique sur tous les moteurs et documentée (#6).
- `input()` affiche d'abord la question : la sortie de `print` est vidée avant chaque lecture.

**Corrections**

- VM : une fonction qui finissait par `if … { return; }` arrêtait tout le programme en silence quand la condition était fausse (#2).
- `sort` sur un tableau mixte (`[3, "a", 1.5]`) : erreur rattrapable au lieu d'un panic Go (interpréteur, VM, binaire Go) ; le binaire C renvoyait le tableau non trié ou plantait (#3).
- Binaire C typé : une fonction nommée comme un mot réservé du C (`double`, `int`, `printf`…) ne compilait pas ; le programme passe en mode dynamique.
- Binaire C : compilé avec `-fwrapv` (débordement d'entier défini, sans coût mesurable) ; `minint / -1` ne plante plus.

**Performance**

- Binaire Go typé : les programmes qui divisent sont environ 2× plus rapides (la pile d'appels est relevée sur la pile Go en cas d'erreur, au lieu d'être tenue à chaque appel). Le contrôle de profondeur coûte environ 25 % sur `fib` (Go typé et dynamique) ; rien pour l'interpréteur, la VM et le C.

**Playground et site**

- Playground : `input()` interactif ; le code au-delà de la hauteur visible de l'éditeur n'est plus masqué ; curseur toujours visible ; Ctrl+Entrée sans effet pendant une exécution ; un worker neuf par exécution.
- Site : en-tête fixé en haut (navigation et langue toujours accessibles) ; le bouton de langue marche après un clic sur une section et la doc change de langue ; lien vers le dépôt GitHub ; statistiques de visite GoatCounter (sans cookie) et décompte des défis réussis.
- Documentation : bibliothèque standard en tableaux (FR/EN), section structs génériques, entiers 64 bits, retour obligatoire et profondeur d'appel.
- Site : fenêtre « Nouveautés » (cette fenêtre) à chaque nouvelle entrée des notes de version, en français et en anglais ; barres de défilement fines ; les fichiers du site ne sont plus servis depuis un ancien cache.
- Licence MIT.

### Retours de test : messages, vérifications, bibliothèque (3 décembre)

Le grand rapport de test #7, traité en entier, sur tous les moteurs (interpréteur, VM, Go, C, `zix.zix`).

**Langage**

- **Appel d'une valeur** : `ajouteur(5)(10)`, `ops[0](7)` (c'était « only a function name can be called »).
- **Lambda récursive** : `var fact = func(n) { … fact(n - 1) … };` voit son propre nom.
- **Bloc nu** `{ … }` (une portée) et **commentaires** `/* … */`.
- **Littéraux scientifiques** : `1e20`, `2.5e-3`, `1E3`.
- **Concaténation de tableaux** : `[1, 2] + [3]`.
- **`equal(a, b)`** : égalité profonde ; `==` compare toujours l'identité des tableaux, maps et structs (documenté).
- `min`, `max` et `sort` acceptent les flottants (`int` et `float` mêlés).

**Erreurs plus strictes**

- `slice` hors limites, `chr` d'un code invalide et `format` avec un nombre d'arguments différent du nombre de `{}` sont des erreurs (le résultat était tronqué, illisible ou incomplet en silence).
- Le checker refuse : un `struct`, une variable ou une fonction déclarés deux fois dans la même portée, une variante d'enum en double, un champ inconnu d'une struct connue, `for` sur un nombre, et un argument qui ne satisfait pas la contrainte d'interface d'une fonction générique.
- Ownership : une globale passée à une fonction qui la garde n'était pas déplacée (mais copiée) quand le paramètre avait le même nom qu'elle.

**Messages**

- Chaîne, `f"…"` ou commentaire non fermés : la ligne d'ouverture (au lieu de la fin du fichier). Accolade non fermée : « expected '}' at end of block (opened on line N) ». `import` d'un fichier absent : « cannot import "x.zix": file not found ».
- Noms de types en minuscules dans les erreurs (`int`, `string`, `array`… au lieu de `INTEGER`, `STRING`…), identiques sur tous les moteurs.
- VM : le nom de la fonction appelée dans « … is not a function » (au lieu de la valeur).
- `zix -fmt` garde l'espace de `- -5` (sinon `--`).
- Binaire Go (`zix -build`) : la pile d'une erreur non rattrapée donne la ligne de chaque appel et nomme les lambdas (`in f, line 7`), comme les autres moteurs ; seule la fonction la plus profonde avait sa ligne (#8).

**Documentation**

- §9 corrigée : les chaînes se copient, un paramètre `ref` renvoyé donne une copie.
- Documentés : `;` facultatif en fin de ligne, valeurs vraies et fausses dans `if` (faux : `false`, `null`, `0`), `m[k]` (erreur) et `get` (`null`) pour une clé absente, `1.0 / 0.0` (erreur) et `sqrt(-1.0)` (`NaN`), affichage des grands flottants (`1e+20`), redéclarations.

**Mises à jour**

- `zix -update` télécharge la dernière version publiée, vérifie son empreinte SHA-256 et remplace l'exécutable en place (sous Windows aussi, où un `.exe` en cours d'exécution ne peut pas être écrasé), puis affiche le titre des nouveautés et le lien vers les notes de version.
- `zix -version` dit si une version plus récente est publiée. Zix ne se connecte au site que pour ces deux commandes ; hors ligne, `-version` reste silencieux.
- Relancer la commande d'installation sur une installation existante affiche « Mis à jour : ancienne → nouvelle » (ou « Déjà à jour ») au lieu de « Installé ».

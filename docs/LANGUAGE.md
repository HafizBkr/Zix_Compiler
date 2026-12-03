# Le langage Zix — guide de référence

Zix est un petit langage **lisible comme Go** avec une **gestion mémoire sûre à la
Rust** (ownership + move, sans ramasse-miettes), et utilisable comme **langage de
scripting** (REPL, bibliothèque standard, JSON, etc.).

- [1. Prise en main](#1-prise-en-main)
- [2. Types et littéraux](#2-types-et-littéraux)
- [3. Variables et portées](#3-variables-et-portées)
- [4. Opérateurs](#4-opérateurs)
- [5. Contrôle de flux](#5-contrôle-de-flux)
- [6. Fonctions et lambdas](#6-fonctions-et-lambdas)
- [7. Collections](#7-collections)
- [8. Structures et énumérations](#8-structures-et-énumérations)
- [9. Mémoire : ownership, move, emprunts, drop](#9-mémoire--ownership-move-emprunts-drop)
- [10. Gestion d'erreurs](#10-gestion-derreurs)
- [11. Modules](#11-modules)
- [12. Bibliothèque standard](#12-bibliothèque-standard)
- [13. Outils et backends](#13-outils-et-backends)

---

## 1. Prise en main

```zix
// bonjour.zix
print("Bonjour, Zix !");
```

```bash
zix bonjour.zix        # exécution (interpréteur)
zix                    # REPL interactif
```

Script exécutable (Unix) grâce au *shebang* :

```zix
#!/usr/bin/env zix
print("script exécutable");
```

```bash
chmod +x script.zix && ./script.zix
```

Une instruction se termine par `;`, qui peut être omis en fin de ligne
(`var x = 1` puis `print(x)` sur la ligne suivante). Deux instructions sur une
même ligne restent séparées par `;`. Les commentaires s'écrivent `// …` jusqu'à
la fin de la ligne, ou `/* … */` sur une ou plusieurs lignes (non imbriqués ;
un `/*` sans `*/` est l'erreur `unterminated comment`).

---

## 2. Types et littéraux

| Type     | Exemple                | Sémantique mémoire |
|----------|------------------------|--------------------|
| `int`    | `42`, `-7`             | copié (Copy)       |
| `float`  | `3.14`, `2.0`, `1e20`, `2.5e-3` | copié (Copy) |
| `bool`   | `true`, `false`        | copié (Copy)       |
| `string` | `"salut"`              | copié (immuable)   |
| `array`  | `[1, 2, 3]`            | **déplacé (Move)** |
| struct   | `Point{x: 1, y: 2}`    | **déplacé (Move)** |

Les chaînes gèrent les séquences d'échappement : `\"`, `\n`, `\t`, `\r`, `\\`.

**Chaînes formatées** : `f"…"` insère la valeur d'expressions entre accolades
(comme `str(…)`) :

```zix
var nom = "Zix";
var age = 36;
print(f"{nom} a {age} ans, l'an prochain {age + 1}.");   // Zix a 36 ans, l'an prochain 37.
print(f"{{accolades}}");                                // {accolades}
```

Une expression entre accolades ne contient pas de guillemet : pour une chaîne,
passer par une variable.

**Flottants** : un littéral avec un exposant (`1e20`, `2.5e-3`, `1E3`) est un
`float`. À l'affichage, un flottant très grand ou très petit s'écrit avec
un exposant, comme en Go : `print(1e20)` affiche `1e+20` ; `1e-7` s'affiche
`1e-07`.

Arithmétique mixte : un `int` est promu en `float` au contact d'un `float`
(`7 / 2` donne `3`, `7.0 / 2` donne `3.5`).

**Entiers** : un `int` est un entier signé de 64 bits, de
`-9223372036854775808` à `9223372036854775807`. Comme en Go ou en Java, un
calcul qui dépasse ces bornes **boucle** sans erreur, de la même façon sur tous
les moteurs : `9223372036854775807 + 1` vaut `-9223372036854775808`. Pour des
valeurs plus grandes, utiliser un `float`. Une conversion qui ne tiendrait pas,
elle, est une erreur : `int(1e21)`, `int("99999999999999999999")`.

---

## 3. Variables et portées

```zix
var x = 10;         // type inféré
var nom = "Zix";
var t array[int] = [];  // type annoté (vérifié, voir §7)
x = x + 1;          // réassignation
x += 2;             // aussi -=, *=, /=, %= (sur t[i] et p.champ aussi)
x++;                // x--
```

Les variables sont à portée de bloc. Une variable à propriétaire unique
(tableau, map, struct) devient invalide après avoir été déplacée (voir §9).
`t[f()] += 1` est refusé (l'indice serait calculé deux fois) : écrire
`var i = f(); t[i] += 1;`.

**Redéclaration** : un nom ne peut être déclaré qu'une fois par portée. Une
seconde déclaration (`var`, `func` ou `struct` du même nom dans la même
portée) est l'erreur `x is already declared`. Un bloc intérieur peut
masquer une variable extérieure (`var x = 2;` dans un `if` ou un bloc nu).

**Bloc nu** : `{ … }` seul, comme instruction, ouvre une portée :

```zix
var x = 1;
{
    var x = 2;      // masque x jusqu'à la fin du bloc
    print(x);       // 2
}
print(x);           // 1
```

---

## 4. Opérateurs

- Arithmétiques : `+` `-` `*` `/` `%`
- Comparaison : `==` `!=` `<` `>` `<=` `>=`
- Logiques (court-circuit) : `&&` `||`
- `+` concatène aussi les chaînes, et les tableaux : `[1, 2] + [3]` donne
  `[1, 2, 3]` (un nouveau tableau).

**Égalité** : `==` compare la valeur des nombres, booléens et chaînes, mais
**l'identité** des tableaux, maps et structs : `[1, 2] == [1, 2]` vaut `false`
(deux tableaux distincts). Pour comparer le contenu, utiliser
`equal(a, b)` (comparaison profonde) : `equal([1, [2]], [1, [2]])` vaut
`true`. Les opérandes de `==` peuvent être de types différents
(`1 == "1"` vaut `false`) ; `1 == 1.0` vaut `true`.

---

## 5. Contrôle de flux

```zix
if x > 0 {
    print("positif");
} else if x == 0 {
    print("nul");
} else {
    print("négatif");
}

while x > 0 {
    x = x - 1;
}

for e in [10, 20, 30] {   // tableaux
    print(e);
}
for c in "abc" {          // caractères d'une chaîne
    print(c);
}

switch jour {
    case "sam", "dim" { print("week-end"); }   // plusieurs valeurs par case
    case "ven" { print("presque !"); }
    default { print("semaine"); }
}
```

**Conditions** : `if` et `while` acceptent une valeur de n'importe quel type.
Sont fausses : `false`, `null` et l'entier `0`. Tout le reste est vrai, y
compris `0.0`, `""` et `[]`. Pour tester une chaîne ou un tableau vide, écrire
`len(s) == 0`.

`for` parcourt un tableau ou une chaîne ; sur un autre type, le checker refuse
le programme (`for: int is not iterable (array or string expected)`).

`break` et `continue` fonctionnent dans `while` et `for`. Le `switch` **ne fait
pas de fallthrough** : la première branche qui correspond termine le switch.

---

## 6. Fonctions et lambdas

**Appel de méthode** : `x.f(a, b)` est l'appel `f(x, a, b)` (syntaxe d'appel
uniforme). Toute fonction peut donc s'utiliser comme une méthode, builtins
compris :

```zix
func crediter(c, montant int) { c.solde = c.solde + montant; return c; }
compte.crediter(10).crediter(5);
print("zix".upper(), [3, 1, 2].sort().len(), "a,b".split(","));
```

**Méthodes d'un type** : `func (r Type) nom(...)` attache `nom` au type. Deux
types peuvent avoir chacun leur `afficher` ; `x.afficher()` choisit selon le
type de `x` à l'exécution (struct, ou type de base comme `string`) :

```zix
struct Point { x int, y int }
func (c Compte) afficher() string { return c.nom + " : " + str(c.solde); }
func (p Point) afficher() string { return format("({}, {})", p.x, p.y); }
for v in [compte, Point{x: 1, y: 2}] { print(v.afficher()); }
func (s string) crier() string { return s.upper() + " !"; }
```

**Interfaces et génériques** : une interface liste des méthodes ; un type la
satisfait s'il les a toutes (même nom, même nombre de paramètres), sans le
déclarer, et les méthodes peuvent venir de n'importe quel fichier du programme.
`implements(x, "Nom")` le teste à l'exécution. Une fonction peut prendre des
paramètres de type `[T, U Contrainte]` :

- la contrainte est vérifiée à chaque appel (`int does not implement Affichable`) ;
- une interface inconnue est une erreur de syntaxe ;
- le checker vérifie `T` : un `return 3` dans une fonction qui renvoie `T` est
  refusé, un même `T` ne peut pas recevoir un `int` et une `string`, et le type
  du résultat est celui des arguments (`premier([1]) + "x"` est refusé).

```zix
interface Affichable { afficher() string; }
func montrer[T Affichable](v T) string { return "<" + v.afficher() + ">"; }
print(implements(pt, "Affichable"));
```

Les méthodes d'un même nom doivent avoir le même nombre de paramètres, ne pas
avoir le nom d'une fonction ordinaire, et être déclarées dans un même fichier.
Sur un type sans cette méthode : erreur `no method afficher for int`.

```zix
func carre(n int) int {
    return n * n;
}

// fonction anonyme (lambda), stockée ou passée en argument :
var doubler = func(x int) int { return x * 2; };
print(doubler(21));                 // 42

// fonctions d'ordre supérieur (paramètres non typés autorisés) :
func map_(f, arr) {
    var out = [];
    for x in arr { out = push(out, f(x)); }
    return out;
}
print(map_(func(n int) int { return n + 1; }, [1, 2, 3]));   // [2, 3, 4]
```

**Appel d'une valeur** : le résultat d'un appel ou un élément de tableau qui
est une fonction s'appelle directement. Dans les messages d'erreur, un tel
appel s'appelle `lambda` :

```zix
func ajouteur(n int) { return func(x) { return x + n; }; }
print(ajouteur(5)(10));                         // 15
var ops = [func(a) { return a * 2; }];
print(ops[0](7));                               // 14
// ajouteur(1)(1, 2) : lambda expects 1 argument(s), got 2
// var t = [1]; t[0](3) : cannot call a value of type int
```

**Lambda récursive** : le nom d'une variable est visible dans la lambda qui
l'initialise, qui peut donc s'appeler elle-même :

```zix
var fact = func(n) { if n <= 1 { return 1; } return n * fact(n - 1); };
print(fact(5));                                 // 120
```

**Retour obligatoire** : une fonction (ou une lambda) qui déclare un type de
retour doit finir chacun de ses chemins par `return`, `raise(…)`, `exit(…)` ou
une boucle `while true` sans `break` ; un `if` sans `else`, un `switch` sans
`default` ou une boucle ordinaire ne suffisent pas. Sinon :
`missing return: f must return int on every path`. Un `match` exhaustif dont
chaque cas renvoie une valeur compte comme terminal.

**Profondeur d'appel** : au plus 16 384 appels imbriqués, programme principal
compris, sur tous les moteurs. Au-delà, l'erreur `stack overflow (too much
recursion)` se rattrape avec `try` ; la pile affichée est abrégée au-delà de
20 lignes.

---

## 7. Collections

### Tableaux

```zix
var a = [1, 2, 3];
print(len(a));        // 3
print(a[0]);          // 1
a = push(a, 4);       // ajoute un élément (renvoie le tableau)
a[0] = 100;           // modifie un élément en place (m["clé"] = v pour une map)
print(slice(a, 1, 3)); // sous-tableau [2, 3]
```

### Tableaux typés : `array[T]`

Le type des éléments peut être annoté : `array[int]`, `array[string]`,
`array[Point]`, `array[array[float]]`. L'annotation est permise sur les
paramètres, les types de retour, les champs de struct et `var` :

```zix
struct Point { x int, y int, nom string }
func somme(t ref array[int]) int {
    var s = 0;
    for v in t { s = s + v; }        // v : int
    return s;
}
var c array[int] = [];
c = push(c, 4);                      // push(c, "x") : erreur
print(somme(ref c));
var pts array[Point] = [Point{x: 1, y: 2, nom: "a"}];
print(pts[0].x + 1);                 // pts[0].x : int
```

Le checker vérifie les éléments des littéraux, `push`, `t[i] = v`, les
affectations, les arguments et les retours (`array[int]` ne va pas dans
`array[string]`). Un `array` sans type reste compatible avec tout tableau
typé. Les types des champs de struct sont vérifiés de la même façon
(`p.x = "un"` est refusé si `x` est un `int`).

En mode strict, un tableau typé est un type connu : il est **déplacé** (passer
par `ref` pour le prêter), et lire un élément ou un champ copiable (`int`,
`float`, `bool`) ne le copie jamais. Les types ne changent pas l'exécution : ils
sont effacés après la vérification.

### Maps typées : `map[string, V]`

```zix
var stock map[string, int] = map();
stock["pommes"] = 3;
put(stock, "poires", 5);
print(stock["pommes"] + get(stock, "poires"));   // 8 : les valeurs sont des int
for k in keys(stock) { print(k); }               // k : string
```

Le checker vérifie les valeurs stockées (`stock["x"] = "trois"`, `put`), le
type des lectures (`stock[k]`, `get`), et que les clés sont des chaînes
(`map[int, V]` est refusé : les clés d'une map Zix sont toujours des chaînes).
En mode strict, lire une valeur copiable (`int`, `float`, `bool`, `string`) ne
la copie pas.

### Maps (dictionnaires)

```zix
var m = map();
put(m, "un", 1);
put(m, "deux", 2);
print(get(m, "un"));   // 1
print(m["deux"]);      // 2   (m["clé"] = v pour écrire)
print(has(m, "trois")); // false
print(keys(m));         // ["un", "deux"]
```

---

## 8. Structures et énumérations

```zix
struct Point {
    x int,
    y int,
}

var p = Point{x: 3, y: 4};
print(p.x, p.y);
p.x = 10;             // assignation de champ

enum Couleur {
    ROUGE,
    VERT,
    BLEU,
}

var c = Couleur.ROUGE;
```

### Enums à données et `match`

Une variante peut porter des données. `match` choisit la branche selon la
variante et lie ses champs :

```zix
enum Forme { Cercle(r float), Rect(l float, h float), Vide }

func aire(f Forme) float {
    match f {
        Cercle(r) => return 3.14 * r * r;
        Rect(l, h) => { return l * h; }
        Vide => return 0.0;
    }
    return 0.0;
}

print(aire(Cercle(2.0)), aire(Rect(2.0, 3.0)), aire(Vide));
match Rect(1.0, 5.0) {
    Rect(_, h) => print("hauteur", h),   // _ : champ ignoré
    _ => print("autre chose"),           // _ : toute autre valeur
}
```

- `Cercle(2.0)` construit une variante ; une variante sans données (`Vide`) est
  une valeur. Chaque variante est une struct (`print` affiche `Cercle{r: 2}`).
- Le corps d'un cas est un bloc ou une instruction ; la virgule est facultative.
- Le compilateur refuse un `match` qui oublie une variante (sans `_`), une
  variante inconnue, un mauvais nombre de champs, un cas en double ou un cas
  placé après `_`. L'enum peut être déclaré plus bas dans le fichier, ou importé.
- `match(texte, motif)` (expressions régulières) reste disponible : c'est une
  instruction `match` seulement quand le mot n'est pas suivi d'une parenthèse.

### Structs génériques

Une struct générique est un **modèle de struct** : `Pile[T]` décrit une pile de
`T`, et `T` est choisi à l'usage. Le même code sert pour une pile d'entiers
comme pour une pile de chaînes.

#### Déclarer

Les paramètres de type se placent entre crochets, après le nom :

```zix
struct Pile[T] { items array[T] }                        // un paramètre
struct Paire[A, B] { gauche A, droite B }                // plusieurs
struct Noeud[T] { valeur T, enfants array[Noeud[T]] }    // récursive
```

#### Créer une valeur

| Écriture | Type obtenu |
|----------|-------------|
| `Pile[int]{items: []}` | `Pile[int]` : argument écrit |
| `Paire{gauche: "Zix", droite: 2026}` | `Paire[string, int]` : déduit des champs |

```zix
var langage = Paire{gauche: "Zix", droite: 2026};
print(langage.droite + 1);           // 2027 : droite est un int
```

Les arguments sont déduits des champs déclarés `T` ou `array[T]`. Une
collection vide (`items: []`) ne dit rien de `T` : écris alors le type,
`Pile[int]{items: []}`.

#### Ajouter des méthodes

Le récepteur reprend les paramètres ; `T` s'utilise ensuite dans les
paramètres et le résultat de la méthode.

```zix
func (p ref mut Pile[T]) empiler(x T) { p.items = push(p.items, x); }
func (p Pile[T]) taille() int { return len(p.items); }

var nombres = Pile[int]{items: []};
nombres.empiler(3);
nombres.empiler(4);
print(nombres.taille(), nombres);    // 2 Pile{items: [3, 4]}
```

#### L'utiliser comme un type

Un type générique va partout où un type est attendu : variable, paramètre,
résultat, champ, élément d'un tableau.

```zix
func somme(p Pile[int]) int {
    var s = 0;
    for x in p.items { s += x; }
    return s;
}

var versions array[Paire[string, int]] = [langage, Paire{gauche: "Go", droite: 2009}];
print(somme(nombres), len(versions));   // 7 2
```

#### Ce que vérifie le compilateur

| Programme | Erreur |
|-----------|--------|
| `Pile[int, string]{items: []}` | `struct Pile expects 1 type argument(s) [T], got 2` |
| `Point[int]{x: 1, y: 2}` | `struct Point is not generic` |
| `Pile[int]{items: ["a"]}` | `array of int cannot contain string` |
| `somme(Pile[string]{items: ["a"]})` | `somme expects Pile[int] as argument 1, got Pile[string]` |
| `langage.droite + "x"` | `invalid operator '+' between int and string` |
| `struct Pile[T Affichable] { ... }` | `a type parameter of a struct cannot have a constraint` |

Le type des valeurs d'un littéral est vérifié pour **toute** struct :
`Point{x: "a", y: 2}` est refusé si `x` est un `int`.

> **Bon à savoir**
>
> - **Pas de contrainte** sur les paramètres d'une struct : seules les fonctions génériques en acceptent (`func f[T Affichable]`).
> - **Effacés à l'exécution** : les arguments de type servent à la vérification, puis disparaissent. `print` affiche `Pile{items: [3, 4]}`, et les quatre moteurs exécutent le même code.

---

## 9. Mémoire : ownership, move, emprunts, drop

Zix garantit la sûreté mémoire **à la compilation**, sans ramasse-miettes.

- Les types **Copy** (`int`, `float`, `bool`) et les chaînes (immuables) se
  copient : réutilisables librement.
- Les types **Move** (tableau, map, struct, closure) ont un **unique
  propriétaire**. Les **déplacer** (affectation, passage à une fonction qui
  garde la valeur) invalide la source :

```zix
var t = [1, 2];
var u = t;          // t est DÉPLACÉ vers u
// print(t);        // ERREUR de compilation : t a été déplacé
print(u);           // OK
var s = "bonjour";
var s2 = s;         // une chaîne se copie : s reste utilisable
print(s, s2);
```

### Emprunts (`ref` / `ref mut`)

Emprunter une valeur permet de l'utiliser **sans la déplacer** :

```zix
func longueur(s ref string) int {   // emprunt partagé (lecture seule)
    return len(s);
}
func vider(a ref mut array) {        // emprunt mutable
    // modifie a sur place
}
```

On peut aussi emprunter **un élément ou un champ** :

```zix
func ajoute(n ref mut int, k int) { n += k; }
var scores = [10, 20, 30];
ajoute(ref mut scores[1], 5);        // scores = [10, 25, 30]
ajoute(ref mut joueur.score, 3);
ajoute(ref mut equipe[0].score, 1);
```

L'élément est retiré du tableau (sans copie) pendant l'instruction, puis remis
à sa place. Comme en Rust, le tableau ou la struct emprunté ne peut pas servir
ailleurs dans la même instruction (`print(scores, f(ref mut scores[0]))` est
refusé), l'indice ne contient pas d'appel, et l'emprunt d'un élément se fait
dans une instruction simple (`var`, affectation, appel, `return`).

### Drop déterministe

Une valeur possédée est **libérée automatiquement** à la fin de sa portée (RAII),
dans l'ordre inverse de création. `zix -drops fichier.zix` trace ces libérations.

---

### Propriété unique (mode strict, par défaut)

Toute valeur non copiable (tableau, map, struct, closure) a **un seul
propriétaire** : aucun partage n'est observable entre deux variables. Les
nombres, booléens et chaînes (immuables) se copient librement. C'est ce
qui permet au binaire C de libérer la mémoire sans ramasse-miettes.

```zix
struct Compte { nom string, solde int }
func (c ref mut Compte) crediter(m int) { c.solde = c.solde + m; }
var a = Compte{nom: "zix", solde: 10};
a.crediter(5);              // récepteur `ref mut` : emprunté automatiquement
var b = clone(a);           // copie explicite : deux propriétaires
var c = a;                  // déplacement : `a` n'est plus utilisable
var premier = comptes[0];   // extraire d'un conteneur donne une copie
```

- Affecter, renvoyer ou stocker une valeur de type connu et non copiable la
  **déplace** ; `clone(x)` fait une copie profonde.
- **Paramètres empruntés par défaut** : une fonction qui ne fait que lire un
  paramètre l'emprunte ; l'appelant garde sa variable, sans copie. Le
  paramètre est pris (déplacé) si la fonction le réaffecte, modifie son
  contenu, le renvoie, le stocke, le passe à une fonction qui le garde ou le
  capture dans une closure.
- Quand le type n'est pas connu à la compilation (élément de tableau, champ,
  paramètre non typé, variable de boucle, paramètre `ref`, globale lue depuis
  une fonction), la valeur est **copiée** au lieu d'être partagée.
- Pour modifier une valeur de l'appelant : paramètre `ref mut` (et récepteur
  de méthode `ref mut`), comme `&mut` en Rust.
- Un emprunt (`ref x`) ne peut être ni stocké ni renvoyé : `return ref x` ou
  `var r = ref x` sont refusés. Un paramètre `ref` renvoyé ou stocké tel quel
  (`func f(r ref array) array { return r; }`) donne une **copie** : modifier le
  résultat ne touche pas la variable de l'appelant.
- Closure : une variable qu'elle modifie lui est transférée ; une variable
  qu'elle lit ne peut plus être modifiée à l'extérieur.
- `put(m, k, v)` modifie `m` en place ; `push`, `send` et `spawn` prennent les
  valeurs qu'on leur passe.

**Moins de copies.** Le compilateur évite la copie quand elle est invisible :
une variable de type inconnu est **déplacée à sa dernière utilisation** (pas
copiée), y compris dans `acc = push(acc, x)` ; `s.f = push(s.f, x)` et
`t[i] = push(t[i], x)` ajoutent **en place** ; `var p = t[i]` n'est pas copié
si `p` est seulement lu ensuite et que le conteneur `t` ne change plus — pour
un conteneur global (ou dans le code de premier niveau), il faut en plus
qu'aucun appel (fonction, méthode, closure, `recv`, `send`, `yield`…) ne
puisse le modifier tant que `p` existe.

**Migration.** `zix -migrate prog.zix` vérifie un programme écrit avant le mode
strict : s'il dépend du partage, la ligne `// zix:shared` est ajoutée en tête
et les points à porter sont listés. Les erreurs d'ownership rappellent les
trois solutions : `ref mut`, `clone(x)`, ou `// zix:shared`.

**Mode partagé.** Une ligne `// zix:shared` dans le fichier principal (ou
l'option `-shared`) rétablit l'ancien comportement : structs, maps et éléments
de tableau partagés entre variables. `selfhost/zix.zix` l'utilise (ses
environnements de closures sont des tableaux partagés).

**Mémoire sans ramasse-miettes (binaire C).** `zix -build -c` produit un
binaire sans GC : chaque valeur est libérée par son propriétaire, à la fin de sa
portée, à la réaffectation, ou quand un temporaire n'est pas utilisé ; une
variable déplacée est vidée (pas de double libération) ; si une erreur est
rattrapée par `try`, les valeurs des fonctions traversées sont libérées. Un
compteur n'intervient que pour les valeurs immuables ou partagées par nature
(chaînes, closures, variables capturées) — et, en mode partagé, pour toutes les
valeurs. Les **cycles** (closure qui se capture, structures qui se
référencent) sont libérés par un détecteur de cycles synchrone (suppression
d'essai, Bacon-Rajan) : il n'examine que les conteneurs dont le compteur a
baissé sans atteindre 0, jamais tout le tas ; test de 100 000 cycles : 4,5 Mo
au lieu de 276 Mo ; un dernier passage a lieu à la fin du programme.
`ZIX_LEAKS=1 ./prog` affiche le nombre d'objets encore vivants à la sortie
(0 attendu ; seule une tâche interrompue par la fin de `main` garde les
variables de sa pile). Vérifié par AddressSanitizer (aucun accès invalide, aucune fuite) sur 24
programmes. Comparé à l'ancien GC : mémoire de 1,6 à 3,5 Mo au lieu de 13 à
15 Mo sur les tests de charge, 2 à 3× plus rapide ; `zix.zix` compilé en C se
vérifie lui-même en 0,05 s / 11 Mo (au lieu de 0,09 s / 41 Mo). Les autres
moteurs (interpréteur, VM, binaire Go) s'exécutent sur le ramasse-miettes de
Go, leur langage hôte.

## 10. Gestion d'erreurs

### Option et Result

Pour une erreur **attendue** (une conversion qui peut échouer, une clé absente),
on renvoie une valeur plutôt que de lever une erreur : `Some(v)` ou `None`,
`Ok(v)` ou `Err(e)`. Ce sont des enums à données, lus avec `match` :

```zix
func divise(a int, b int) {
    if b == 0 { return Err("division par zéro"); }
    return Ok(a / b);
}
match divise(7, 2) {
    Ok(q) => print("quotient", q),
    Err(e) => print("erreur :", e),
}
match parse_int("4x2") { Ok(n) => print(n), Err(e) => print("pas un nombre") }
match lookup(stock, "kiwis") { Some(n) => print(n), None => print("absent") }
print(unwrap_or(parse_int("?"), 0));   // 0
```

| Fonction | Rôle |
|----------|------|
| `parse_int(s)`, `parse_float(s)` | `Ok(nombre)` ou `Err(message)` |
| `try_int(s)`, `try_float(s)` | `[true, nombre]` ou `[false, message]` (sans `try`) |
| `lookup(m, k)` | `Some(m[k])` ou `None` si la clé est absente |
| `unwrap(x)` | la valeur de `Some` / `Ok` ; erreur sur `None` / `Err` |
| `unwrap_or(x, défaut)` | la valeur, ou `défaut` |
| `is_some`, `is_none`, `is_ok`, `is_err` | test de la variante |

Ces définitions (le « prélude ») sont ajoutées automatiquement au programme
qui en utilise un nom ; un programme peut définir les siennes à la place.

### try / catch

```zix
try {
    var n = int(ligne);       // peut échouer
    total = total + n;
} catch err {
    print("ignoré :", err);   // err = message d'erreur ; le script continue
}
```

Les erreurs d'exécution non rattrapées indiquent la **ligne** (`line 7: index out of bounds...`)
et la pile d'appels ; dans un `catch`, la variable reçoit le message seul, sans `line N:`.

Pour signaler une erreur soi-même :

```zix
func diviser(a int, b int) int {
    if b == 0 { raise("division impossible"); }
    return a / b;
}
```

---

### Concurrence : tâches et canaux

`spawn(f, args...)` lance `f(args...)` dans une nouvelle tâche ; les tâches
communiquent par canaux : `channel()` (rendez-vous) ou `channel(n)` (tampon de
`n` valeurs), `send(c, v)`, `recv(c)`, `close(c)`, et `yield()` cède la main.

```zix
func producteur(c, n int) {
    for k in range(n) { send(c, k * k); }
    close(c);
}
var c = channel();
spawn(producteur, c, 4);
var v = recv(c);
while v != null {                  // recv donne null quand le canal est fermé et vide
    print(v);
    v = recv(c);
}

var r = select([c1, c2]);          // [indice du canal, valeur] : le premier prêt
var nombres = channel[int](3);     // canal typé : send(nombres, "x") est refusé
func somme(c chan[int]) int { return recv(c) + recv(c); }
```

- `null` est un littéral (`v == null`).
- `select(canaux)` attend sur plusieurs canaux : le premier prêt dans l'ordre
  (valeur disponible ou canal fermé, valeur `null`), sinon le premier servi.
- `channel[T](n)` : le checker vérifie `send` (type de la valeur), `recv` (type
  du résultat) et les paramètres `chan[T]` ; à l'exécution, `send` vérifie aussi
  le type (`send: channel of int, got string`).

- **Ordonnancement coopératif et déterministe** : une seule tâche s'exécute à
  la fois et ne cède la main qu'en se bloquant sur un canal ou par `yield()`.
  La sortie est la même à chaque exécution et sur les 5 moteurs (pas de vrai
  parallélisme sur plusieurs cœurs).
- Comme en Go, le programme s'arrête quand le programme principal se termine.
- Une valeur envoyée (`send`) ou passée à `spawn` est **déplacée** (ownership).
- Erreurs : `deadlock: all tasks are blocked` quand plus aucune tâche n'est
  prête ; une erreur non rattrapée dans une tâche est relancée dans le programme
  principal là où il attend (`task error: ...`), rattrapable par `try`.
- Backend C : chaque tâche a une pile de 8 Mo réservée (occupée seulement à
  l'usage) ; un débordement donne `stack overflow (too much recursion)`,
  rattrapable, au lieu d'un plantage.

### Parallélisme : `parallel_map`

`parallel_map(tableau, f)` calcule `[f(x) pour x dans tableau]` sur tous les
cœurs de la machine :

```zix
func fib(n int) int { if n < 2 { return n; } return fib(n - 1) + fib(n - 2); }
print(parallel_map([25, 26, 27, 28], fib));      // dans l'ordre du tableau
var stats = parallel_map(range(5), func(x int) { return Stat{n: x, carre: x * x}; });
```

- **Déterministe** : les résultats sont dans l'ordre ; si plusieurs appels
  échouent, l'erreur levée est celle du plus petit indice
  (`parallel_map: division by zero`), à la ligne de l'appel.
- **f doit être pure** : `print`, `spawn` et les canaux y sont interdits
  (`print is not allowed in a parallel function`) ; elle peut lire les
  variables englobantes mais ne doit pas modifier de valeur partagée ; elle
  renvoie des données (pas de fonction ni de canal).
- Fonctionnement : interpréteur, VM et binaire Go utilisent un fil
  d'exécution par cœur (un interpréteur ou une VM par fil) ; le binaire C
  utilise un processus par cœur (`fork`), les résultats revenant sérialisés ;
  `selfhost/zix.zix` calcule en séquence (même résultat). Un `parallel_map`
  imbriqué est calculé en séquence.
- Gain mesuré (16 × fib(27), 16 cœurs) : interpréteur ×5, VM ×6,7, Go ×5, C ×4,5.

## 11. Modules

```zix
// mathlib.zix
func cube(n int) int { return n * n * n; }
struct Vec { x int, y int }
```

```zix
// main.zix
import "mathlib.zix";
print(cube(3));               // 27
var v = Vec{x: 1, y: 2};      // structs importées reconnues
```

Les imports sont résolus et dédupliqués au chargement.

**Avec un alias**, les noms du module (fonctions, variables) restent dans leur
propre espace de noms et n'entrent pas en collision avec ceux du programme :

```zix
import "geo.zix" as geo;
func aire(c) { return c * c; }   // pas de conflit avec geo.aire
print(geo.aire(2.0), geo.PI);
```

Les structs et énums d'un module restent globales.

**Paquets.** `zix get <url-git> [nom]` clone le dépôt (`git clone --depth 1`)
dans `~/.zix/pkg/<nom>` (la variable `ZIX_PATH` remplace `~/.zix` ; le nom
par défaut est celui du dépôt sans `.git`) et l'ajoute au fichier `zix.mod`
du répertoire courant (une ligne `nom url` par dépendance). `zix get` sans
argument installe tout ce que liste `zix.mod`. Un import sans `.zix` désigne
un paquet et charge son `main.zix` :

```zix
import "mathx" as m;      // ~/.zix/pkg/mathx/main.zix
print(m.carre(4));
```

Si le paquet est absent : `package mathx not installed (run: zix get <url>)`.
L'interpréteur auto-hébergé (`selfhost/zix.zix`) ne gère pas les paquets.

---

## 12. Bibliothèque standard

Ces fonctions sont disponibles partout, sans `import`. Elles s'appellent aussi
comme des méthodes : `upper(s)` s'écrit `s.upper()`, `len(t)` s'écrit `t.len()`.

### Base

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `print(a, b, …)` | affiche ses arguments, séparés par un espace | `print("x", 1)` → `x 1` |
| `len(x)` | longueur d'une chaîne, d'un tableau ou d'une map | `len([1, 2, 3])` → `3` |
| `str(x)` | convertit en chaîne | `str(42) + "!"` → `"42!"` |
| `int(x)` | convertit en entier (un flottant est tronqué ; hors de l'intervalle d'un `int` : erreur) | `int("12")` → `12` ; `int(3.9)` → `3` |
| `float(x)` | convertit en flottant | `float("2.5")` → `2.5` |
| `try_int(s)`, `try_float(s)` | convertit sans erreur : `[réussi, valeur ou message]` | `try_int("12")` → `[true, 12]` |
| `range(n)`, `range(a, b)` | entiers de 0 (ou `a`) jusqu'à `n` (ou `b`) exclu | `range(2, 5)` → `[2, 3, 4]` |
| `input()` | lit une ligne de l'entrée (sans le retour à la ligne) | `var nom = input();` |
| `cli_args()` | arguments passés au programme | `zix prog.zix a b` → `["a", "b"]` |
| `exit(code)` | termine le programme avec ce code | `exit(1)` |

### Chaînes

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `upper(s)`, `lower(s)` | majuscules, minuscules | `upper("zix")` → `"ZIX"` |
| `trim(s)` | retire les espaces au début et à la fin | `trim("  zix  ")` → `"zix"` |
| `split(s, sép)` | découpe en tableau | `split("a,b,c", ",")` → `["a", "b", "c"]` |
| `join(t, sép)` | assemble un tableau de chaînes | `join(["a", "b"], "-")` → `"a-b"` |
| `contains(s, x)` | `s` contient-elle `x` ? | `contains("bonjour", "jour")` → `true` |
| `starts_with(s, p)`, `ends_with(s, p)` | commence / finit par `p` ? | `ends_with("zix.zix", ".zix")` → `true` |
| `replace(s, avant, après)` | remplace toutes les occurrences | `replace("a-b-c", "-", "+")` → `"a+b+c"` |
| `repeat(s, n)` | répète `n` fois | `repeat("ab", 3)` → `"ababab"` |
| `ord(c)`, `chr(n)` | code d'un caractère, et l'inverse (`chr` d'un code invalide, négatif ou au-delà de `0x10FFFF` : erreur) | `ord("A")` → `65` ; `chr(90)` → `"Z"` |
| `format(modèle, …)` | remplace chaque `{}` par un argument ; il faut autant d'arguments que de `{}`, sinon erreur | `format("{} + {} = {}", 1, 2, 3)` → `"1 + 2 = 3"` |

Pour insérer des variables dans un texte, les chaînes formatées sont souvent
plus lisibles : `f"{nom} a {age} ans"`.

### Tableaux et maps

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `push(t, x)` | renvoie le tableau avec `x` à la fin (à réaffecter) | `t = push([1, 2], 3)` → `[1, 2, 3]` |
| `slice(x, début, fin)` | morceau d'un tableau ou d'une chaîne (`fin` exclue) ; des bornes hors de `0 ≤ début ≤ fin ≤ len(x)` sont une erreur, comme `t[i]` | `slice([1, 2, 3, 4], 1, 3)` → `[2, 3]` |
| `reverse(x)` | inverse un tableau ou une chaîne | `reverse("zix")` → `"xiz"` |
| `sort(t)` | tableau trié : nombres (`int` et `float` mêlés) ou chaînes ; un tableau mêlant nombres et chaînes est une erreur | `sort([3.5, -1, 2])` → `[-1, 2, 3.5]` |
| `equal(a, b)` | égalité du contenu (tableaux, maps, structs, en profondeur) | `equal([1, 2], [1, 2])` → `true` |
| `map()` | crée une map vide | `var m = map();` |
| `put(m, clé, v)` | ajoute ou remplace (modifie `m`) | `put(m, "a", 1);` → `m` vaut `{a: 1}` |
| `get(m, clé)` | valeur d'une clé, `null` si elle n'existe pas | `get(m, "a")` → `1` |
| `has(m, clé)` | la clé existe-t-elle ? | `has(m, "z")` → `false` |
| `keys(m)` | tableau des clés | `keys(m)` → `["a"]` |

Les crochets font presque la même chose : `m["a"] = 1` et `m["a"]`. Une
différence : lire `m["z"]` sur une clé absente est une **erreur**
(`key not found: "z"`, rattrapable avec `try`), alors que `get(m, "z")` renvoie
`null`. Utiliser `has` ou `get` quand la clé peut manquer.

### Maths

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `abs(x)` | valeur absolue | `abs(-3)` → `3` |
| `min(a, b)`, `max(a, b)` | plus petit, plus grand (nombres, `int` et `float` mêlés ; à égalité, le premier) | `max(2, 7.5)` → `7.5` |
| `sqrt(x)`, `pow(x, y)` | racine carrée, puissance (flottants) | `sqrt(16)` → `4` ; `pow(2, 10)` → `1024` |
| `floor(x)`, `ceil(x)`, `round(x)` | arrondi vers le bas, le haut, le plus proche (entier) | `round(2.5)` → `3` |
| `random()` | flottant au hasard, entre 0 et 1 (exclu) | `random()` → `0.42…` |
| `random_int(n)` | entier au hasard, de 0 à `n` exclu | `random_int(6) + 1` → un dé |

Une division par zéro est une erreur (`division by zero`), y compris entre
flottants : `1.0 / 0.0` ne donne pas `+Inf`. Les autres calculs flottants
suivent IEEE 754 : `sqrt(-1.0)` vaut `NaN`, un dépassement donne `+Inf`
(`1e300 * 1e10`).

### JSON

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `json_parse(s)` | lit du JSON (objets → maps ; un entier qui ne tient pas dans un `int` devient un `float`) | `json_parse("{\"x\": [1, 2]}")` → `{x: [1, 2]}` |
| `json_str(x)` | écrit en JSON compact | `json_str(m)` → `{"a":1}` |
| `json_pretty(x)` | écrit en JSON indenté de 2 espaces | `json_pretty(m)` |

Les maps et les structs deviennent des objets JSON aux clés triées par ordre
alphabétique (pas dans l'ordre d'insertion ni de déclaration).

### Fichiers et système

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `read_file(chemin)` | contenu d'un fichier | `read_file("notes.txt")` → `"un\ndeux\n"` |
| `read_lines(chemin)` | lignes d'un fichier | `read_lines("notes.txt")` → `["un", "deux"]` |
| `write_file(chemin, texte)` | écrit (remplace) un fichier | `write_file("notes.txt", "un\ndeux\n")` |
| `exists(chemin)`, `is_dir(chemin)` | existe ? est un dossier ? (`false` si absent) | `is_dir(".")` → `true` |
| `list_dir(chemin)` | noms contenus dans un dossier | `list_dir("d")` → `["e"]` |
| `mkdir(chemin)` | crée un dossier (et ses parents) | `mkdir("d/e")` |
| `remove(chemin)` | supprime (un dossier avec son contenu) | `remove("d")` |
| `getenv(nom)` | variable d'environnement (`""` si absente) | `getenv("HOME")` |
| `exec(commande)` | sortie d'une commande shell (erreur si elle échoue) | `exec("echo zix")` → `"zix\n"` |
| `now()` | heure actuelle, en secondes depuis 1970 | `now()` → `1796225503` |
| `sleep(ms)` | attend `ms` millisecondes | `sleep(500)` |
| `http_get(url)` | contenu d'une page web | `http_get("https://example.org")` |

### Chemins et dates

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `path_join(a, b)` | assemble deux morceaux de chemin | `path_join("docs", "a.md")` → `"docs/a.md"` |
| `path_base(p)`, `path_dir(p)` | nom du fichier, dossier parent | `path_dir("docs/a.md")` → `"docs"` |
| `path_ext(p)` | extension | `path_ext("docs/a.md")` → `".md"` |
| `date(ts)` | date lisible (UTC) | `date(0)` → `"1970-01-01 00:00:00"` |
| `date_format(ts, fmt)` | date au format voulu (UTC ; `%Y %m %d %H %M %S %%`) | `date_format(0, "%d/%m/%Y")` → `"01/01/1970"` |

### Expressions régulières

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `matches(s, motif)` | la chaîne correspond-elle au motif ? | `matches("2026", "^\\d+$")` → `true` |
| `find_all(motif, s)` | toutes les correspondances | `find_all("\\d+", "a1 b22")` → `["1", "22"]` |
| `match(motif, s)` | comme `matches`, motif en premier | `match("^\\d+$", "2026")` → `true` |

> `match` et `find_all` prennent le **motif en premier**. Préférez `matches`,
> qui prend la chaîne d'abord, comme les autres fonctions de chaînes :
> `s.matches("^\\d+$")`.

### Options, types et erreurs

| Fonction | Ce qu'elle fait | Exemple → résultat |
|----------|-----------------|--------------------|
| `parse_flags(args)` | lit `--nom=valeur` et `--nom` ; le reste va dans `"_"` | `parse_flags(["--nom=zix", "--v", "f.txt"])` → `{_: [f.txt], nom: zix, v: true}` |
| `type_of(x)` | `"int"`, `"float"`, `"string"`, `"bool"`, `"array"`, `"map"`, `"struct"`, `"func"` ou `"null"` | `type_of([1])` → `"array"` |
| `type_name(x)` | comme `type_of`, avec le nom d'une struct | `type_name(Compte{nom: "z"})` → `"Compte"` |
| `raise(message)` | lève une erreur, rattrapable par `try` / `catch` | `raise("oups")` |

Voir aussi : `clone` ([propriété unique](#propriété-unique-mode-strict-par-défaut)),
`lookup` et `parse_int` ([Option et Result](#option-et-result)), `spawn`,
`channel`, `send`, `recv`, `select` ([concurrence](#concurrence-tâches-et-canaux))
et [`parallel_map`](#parallélisme-parallel-map).

```zix
var data = json_parse(read_file("config.json"));
print(format("{} entrées", len(keys(data))));
```

---

## 13. Outils et backends

Zix partage un seul AST entre quatre backends d'exécution :

| Commande | Backend | Caractéristique |
|----------|---------|-----------------|
| `zix prog.zix`      | Interpréteur (défaut) | langage complet + scripting |
| `zix -vm prog.zix`  | Machine virtuelle (bytecode) | langage complet, 1,5× à 3× plus rapide |
| `zix -go prog.zix`  | Transpileur Go (affiche le source) | vitesse native |
| `zix -c prog.zix`   | Transpileur C (affiche le source) | vitesse native |
| `zix -build prog.zix -o prog` | exécutable natif via Go | |
| `zix -build -c prog.zix -o prog` | exécutable natif via gcc | |

> Les quatre backends couvrent tout le langage, avec la même sémantique et le
> même affichage que l'interpréteur. Différences connues du backend C :
> expressions régulières POSIX (et non RE2 : `\d`, `\w`, `\s` sont traduits,
> mais une alternative prend la correspondance la plus longue), majuscules /
> minuscules Unicode limitées aux alphabets latin, grec et cyrillique, `https`
> seulement si libcurl est installée.

**Boucles natives (backend C).** Une boucle numérique (entiers, flottants,
booléens, tableaux de ces types, champs `int`/`float`/`bool` de structs, `len`,
`range`, `push`) est compilée deux fois : en C natif (`int64_t`, `double`,
éléments lus sans boîte) et en code générique. À l'entrée de la boucle, le
binaire vérifie les types réels des variables et l'homogénéité des tableaux
(mémorisée : O(1) d'une boucle à l'autre), puis choisit la version. Les
annotations (`array[int]`, `x float`) servent d'indices ; si elles sont
fausses, la version générique s'exécute, avec le même résultat. Exemples :
somme d'un `array[int]` 0,54 s → 0,04 s (Go : 0,04 s), énergie d'un
`array[Point]` 0,17 s → 0,02 s. Une boucle qui appelle une fonction ou manipule
des chaînes reste générique.

Autres options :

| Option | Effet |
|--------|-------|
| `zix -fmt prog.zix`      | reformate le source (indentation, espaces ; commentaires gardés) |
| `zix -tokens prog.zix`   | affiche le flux de tokens |
| `zix -ast prog.zix`      | affiche l'arbre syntaxique |
| `zix -check prog.zix`    | s'arrête après l'analyse sémantique + ownership |
| `zix -version`           | version de zix, et si une version plus récente est publiée |
| `zix -update`            | installe la dernière version publiée (empreinte SHA-256 vérifiée) |
| `zix -drops prog.zix`    | trace les libérations de mémoire |
| `zix -bytecode prog.zix` | affiche le bytecode de la VM |
| `zix -cpuprofile f.prof prog.zix` | profil CPU (à lire avec `go tool pprof`) |
| `zix -dynamic -go` / `-c` / `-build` | force le mode dynamique des transpileurs |

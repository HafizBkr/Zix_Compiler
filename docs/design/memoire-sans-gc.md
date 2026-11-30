> **Avancement.** Décision : ownership strict (propriété unique, comme Rust),
> introduit comme mode `-strict` pour ne pas casser les programmes existants ni
> `selfhost/zix.zix` (qui partagent massivement maps et tableaux).
> - **M1 fait (v1.13)** : checker strict + réécriture (copies implicites quand le
>   type n'est pas connu, `clone`, récepteurs `ref`/`ref mut` empruntés
>   automatiquement, captures des closures, emprunts non stockables) ; parité
>   interpréteur / VM / Go / C (`TestStrictParity`), erreurs de référence
>   (`TestStrictErrors`).
> - **M2 + M3 faits (v1.14)** : `zix -strict -nogc -build -c` — libérations
>   insérées par le générateur C (fin de portée, réaffectation, temporaires,
>   avant return / break / continue ; variables déplacées vidées), runtime
>   `malloc`/`free` sans mark-sweep ; compteur réservé aux valeurs immuables
>   ou partagées par nature. `TestNoGC` : 17 programmes sous ASan (0 accès
>   invalide, 0 double libération, 0 fuite hors erreurs rattrapées).
> - **M5 fait (v2.0)** : mode strict par défaut (natif et auto-hébergé :
>   check.zix porte les règles, zix.zix insère les copies), `// zix:shared`
>   pour l'ancien mode ; erreurs rattrapées et concurrence sans fuite ; le
>   ramasse-miettes du runtime C est **supprimé** (les programmes partagés,
>   dont zix.zix, y sont gérés par comptage de références). Mémoire 4 à 7×
>   plus basse, temps égal ou meilleur (fib : 0,07 s contre 0,06 s).
> - **Reste** : cycles en mode partagé ; `Rc`/`Weak` explicites ; tableaux
>   typés (moins de copies implicites) ; porter zix.zix au mode strict.

# Supprimer le GC du backend C

## État actuel
`docs/LANGUAGE.md` annonce une mémoire sans GC, mais `ctranspile/zrt.c.in` embarque un mark-sweep conservateur ; `ownership/` ne couvre que partiellement (move de string/array, emprunts à l'échelle de l'appel, drops tracés par `-drops`). Le GC est donc le vrai filet de sécurité.

## Prérequis
1. **Ownership complet et sain** : tous les types Move (struct, map, closures, enums), flux de contrôle (if/boucles/`break`/`return` : états « moved » fusionnés aux jointures), move partiel de champs, move dans une closure.
2. **Emprunts** : `ref` partagé xor `ref mut` exclusif ; sans lifetimes, on interdit de **stocker** ou **retourner** un emprunt (champ `ref`, retour `ref`). Un emprunt ne vit que le temps de l'appel.
3. **Insertion des drops** (passe après le checker, annote l'AST) : fin de portée en ordre inverse, avant chaque `return`/`break`/`continue`, à la réaffectation (drop de l'ancienne valeur), jamais pour une variable déplacée (drop flags dynamiques si le move est conditionnel). Drop récursif des champs.
4. **Runtime C** : `malloc/free` + fonctions `drop_T` générées par type ; plus de racines ni de mark-sweep.

## Cas difficiles
- **Closures** : closure = struct (code + environnement possédé), capture par move, droppée comme une valeur.
- **Cycles** : l'ownership unique les interdit par construction (arbre de propriété). Pour les graphes, un type explicite `Rc[T]` / `Weak[T]` (comptage de références) en repli *opt-in*, qui demande les génériques (voir `generiques-interfaces.md`). Transition possible : refcount automatique pour ce que le checker ne prouve pas unique.
- **Partage implicite de strings/arrays** : préférer la copie explicite (`clone()`).
- Builtins qui renvoient des vues : copie ou emprunt court.

## Jalons mesurables
| Jalon | Critère |
|---|---|
| M1 checker complet | tests négatifs : 100 % des use-after-move rejetés ; 0 faux positif sur `examples/` |
| M2 drops dans l'AST | `-drops` identique interpréteur/C ; allocations == libérations sur les tests |
| M3 C sans GC (`-nogc`) | valgrind/ASan : 0 fuite, 0 double free sur toute la suite |
| M4 `Rc/Weak` | test de graphe cyclique sans fuite |
| M5 GC retiré | `bench/` : mémoire de pointe <= GC actuel, temps équivalent ; code GC supprimé |

## Étapes
1. Audit des trous de `ownership/` + tests négatifs (≈ 1 sem).
2. Flux de contrôle, champs, closures, drop flags (≈ 3 sem).
3. Règles d'emprunt strictes (≈ 1 sem).
4. Passe d'insertion des drops + `drop_T` en C (≈ 2 sem).
5. Mode `-nogc` + ASan en CI (≈ 1 sem).
6. `Rc/Weak` (≈ 1,5 sem, après génériques).
7. Retrait du GC, bascule par défaut (≈ 0,5 sem).

Total : ≈ 10 semaines-personne ; risque principal : la complétude du checker (chaque trou devient un use-after-free).

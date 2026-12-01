# Benchmarks Zix

Mesure Zix face à C, Go et Rust sur un workload identique, pour **situer** Zix et
**guider l'optimisation** (plus rapide, plus léger, moins consommateur).

```bash
./bench/run.sh        # fib(30)
./bench/run.sh 32     # plus gros
```

## Mesures du 1er décembre 2026 (tous les moteurs)

Machine : Lenovo ThinkPad E14 Gen 7, Intel Core Ultra 7 255H (16 cœurs), 32 Go,
Ubuntu 24.04.5 (noyau 7.0.0), gcc 13.3 `-O2`, rustc 1.97.1 `-O`, go 1.23.2.
Meilleur temps sur 3 (10 pour le tableau du site), pic RSS.

| Moteur | fib(35) | `while` 100 M tours |
|---|---|---|
| `zix -build -c` | 0,01 s (1,5 Mo) | 0,06 s (1,6 Mo) |
| `zix -build` (Go) | 0,04 s (1,9 Mo) | 0,06 s (1,8 Mo) |
| `zix -vm` | 1,24 s (8 Mo) | 0,78 s / 10 M tours (16 Mo) |
| `zix` (interpréteur) | 2,47 s (8 Mo) | 1,21 s / 10 M tours (13 Mo) |
| C `-O2` | 0,01 s (1,5 Mo) | 0,07 s (1,5 Mo) |
| Rust `-O` | 0,02 s (2,0 Mo) | |
| Go | 0,04 s (1,6 Mo) | |

fib(40), 331 M appels : Zix `-build -c` 0,10 s · C 0,10 s · Rust 0,17 s · Go 0,30 s ·
Zix `-build` 0,37 s. Boucle 100 M : Zix `-build -c` 0,05 s · C 0,06 s · Rust 0,06 s · Go 0,05 s ·
Zix `-build` 0,06 s.

Corrigé : le mode typé du backend Go accepte `/`, `%` (division par zéro
vérifiée, même message et même pile que l'interpréteur) et `for i in range(…)`
(boucle compteur). La boucle `while` passe de 2,98 s à 0,06 s ; la boucle
`range` de 7,4 s et 4,6 Go à 0,08 s et 1,8 Mo.

## Résultats de référence (historique, interpréteur seul)

Machine de mesure : Linux x86-64, gcc 13 `-O2`, rustc `-O`, go 1.23.
Temps = meilleur sur 3 exécutions ; RSS = pic mémoire.

### fib(30) — 832040 (~2,69 M appels)

| Langage        | Temps    | Mémoire (RSS) |
|----------------|----------|---------------|
| C (`-O2`)      | < 0,01 s | ~1,5 Mo       |
| Rust (`-O`)    | < 0,01 s | ~1,9 Mo       |
| Go             | ~0,01 s  | ~1,8 Mo       |
| **Zix** (interp) | **~2,9 s** | **~11,4 Mo** |

### Coût par appel (natifs mesurés sur fib(35), ~29,9 M appels)

| Langage | ns / appel | vs C   |
|---------|-----------:|-------:|
| C       | ~1,0       | 1×     |
| Rust    | ~1,7       | ~1,7×  |
| Go      | ~3,0       | ~3×    |
| **Zix** | **~1082**  | **~1000×** |

### Boucle Zix

`while` 1 000 000 itérations : **~0,70 s**, ~7,4 Mo (~700 ns / itération).

## Lecture honnête

Zix est un **interpréteur tree-walking** : il reparcourt l'AST à chaque
opération. La comparaison avec du natif compilé n'est pas une égalité de combat —
elle chiffre « l'impôt interpréteur » et nous dit **quoi optimiser**.

## Optimisations déjà appliquées (interpréteur)

Guidées par le profileur (`go test -bench -cpuprofile`, hotspots = opérations de
map + allocations).

| Optimisation | Effet |
|---|---|
| ✅ Cache des petits entiers (`-256..4096`) | moins d'allocations sur l'arithmétique |
| ✅ Pas de portée fille pour `if`/`while` sans déclaration | zéro allocation par tour |
| ✅ **Environnement en slices + stockage inline** (plus de map, plus de hachage) | ~2× moins d'allocations, lookups sans hash |
| ✅ **`ReturnValue` réutilisé** (déballé aussitôt) | une allocation de moins par `return` |
| ✅ **Appel : fonction utilisateur d'abord + args sans slice** | plus de hash builtins, −1 alloc/appel |
| ✅ **Littéraux mémoïsés dans l'AST** | plus de réallocation d'une constante dans une boucle |
| ✅ **Recyclage des environnements** (pool) pour les appels sûrs | **quasi zéro allocation par appel** (fib : 242 849 → 90 allocs) |
| ✅ Suivi des drops/déplacements seulement sous `-drops` | chemin chaud allégé |

**Gain mesuré :**

| | fib(30) | ns/appel | boucle 1M | Écart vs natif |
|---|---|---|---|---|
| Interpréteur de départ | ~2,9 s | ~1082 | ~0,66 s | ~1000× |
| **Après optimisations** | **~0,30 s** | **~112** | **~0,10 s** | **~110×** |

Soit **~10× plus rapide** que le point de départ, mémoire stable (~8 Mo),
~5× moins d'allocations. L'écart avec C/Rust/Go est passé de ~1000× à ~110×.

## Interpréteur vs interpréteur : Zix face à Python

Comparaison juste : Zix contre **CPython 3.12** (lui aussi un interpréteur).
Zix a deux interpréteurs — le tree-walker (défaut) et la **VM bytecode** (`-vm`,
comme CPython). `fib` récursif :

| | fib(30) | fib(32) |
|---|---|---|
| **Zix VM** (`-vm`, bytecode) | **~0,09 s** | **~0,28 s** |
| **Python 3.12** | ~0,06 s | ~0,17 s |
| Zix tree-walker (défaut) | ~0,17 s | ~0,52 s |

La **VM bytecode de Zix est au niveau de Python** (~1,5×, même ordre de grandeur)
et **2× plus rapide** que le tree-walker. Le tree-walker reparcourt l'AST ; la VM
compile une fois puis exécute du bytecode (fetch-decode-execute), comme CPython.
(Pour la *vitesse native*, les transpileurs `-go`/`-c` dépassent largement Python.)

## Les moteurs natifs : transpileurs Zix → Go et Zix → C

`run.sh` inclut les lignes **« Zix→C »** et **« Zix→Go »** : le programme Zix est
transpilé puis compilé (gcc / go build). Résultat sur `fib(40)` (~331 M appels) :

| | Temps | ns/appel |
|---|---|---|
| C `-O2` | 0,09 s | 0,30 |
| **Zix → C** (gcc `-O2`) | **0,09 s** | **0,30** |
| Rust `-O` | 0,17 s | 0,51 |
| Go | 0,29 s | 0,88 |
| **Zix → Go** | 0,36 s | 1,09 |
| Zix interprété | 36,8 s | ~111 |

**Le transpileur C met Zix à la vitesse de C** (et devant Rust/Go ici) : après
compilation, c'est du natif. Le transpileur Go donne la vitesse de Go.

## Ce qui reste

- Un interpréteur ne battra jamais le natif sur du calcul pur — mais on a
  désormais **les deux backends natifs** pour quand la vitesse compte.
- Les transpileurs ne couvrent encore que le sous-ensemble impératif numérique.
  Les étoffer (structs, tableaux, maps…) permettrait de compiler **tout**
  programme Zix en natif — y compris, à terme, le compilateur Zix lui-même.

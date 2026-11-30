> **Implémenté en v1.12** sous forme de builtins (`spawn`, `channel`, `send`, `recv`, `close`, `yield`), avec un ordonnancement coopératif déterministe ; `select`, `chan[T]` typé restent à faire ; le vrai parallélisme existe sous la forme de `parallel_map` (fonctions pures, résultat déterministe).

# Concurrence : `spawn` et canaux

## Proposition
```zix
var c = chan[int](4);          // canal borné (0 = rendez-vous)
spawn travailler(c, data);     // lance une tâche
c.send(42);   var v = c.recv();   c.close();
select { case v = c.recv(): ... default: ... }
```
Syntaxe à la Go, sûreté à la Rust : **pas de mémoire partagée mutable**, on communique par transfert de propriété.

## Ownership et tâches
- Les arguments de `spawn` sont **déplacés** dans la tâche (règle déjà appliquée aux appels de fonctions utilisateur par `ownership/`) : la source est invalide après `spawn`.
- `c.send(x)` déplace `x` vers le canal ; `recv()` donne un nouveau propriétaire. Aucun emprunt (`ref`) ne peut traverser un `spawn` (pas de lifetimes, donc interdit simplement).
- Les types Copy circulent librement. Les closures passées à `spawn` capturent par move uniquement ; le checker ownership signale la réutilisation d'une variable capturée.

## Pourquoi l'interpréteur n'est pas sûr aujourd'hui
`interp/interp.go` stocke la ligne courante dans la globale `curLine` (écrite à chaque nœud) pour situer les erreurs. Deux goroutines l'écraseraient (data race, messages d'erreur faux, `go test -race` échoue). Plan : déplacer `curLine` et tout état mutable global dans un contexte de tâche passé à l'évaluation. Même chantier pour la VM : pile et frames par tâche.

## Plan par backend
- **Interpréteur** : après suppression des globales, une goroutine Go par tâche, canaux = `chan object.Object`.
- **VM** : une `VM` par tâche (pile propre), canaux partagés ; ordonnanceur coopératif en repli.
- **Transpileur Go** : `spawn` -> `go`, `chan` -> `chan T` (quasi gratuit).
- **Transpileur C** : `pthread` + canal à mutex/condvar ; le GC conservateur doit devenir stop-the-world avec enregistrement des piles de chaque thread, ou disparaître (voir `memoire-sans-gc.md`). Étape intermédiaire : tâches coopératives (ucontext) sur un seul thread, sans toucher au GC.
- **Selfhost** : après l'interpréteur Go ; spawn/chan comme primitives natives.

## Étapes
1. Retirer `curLine`/globales de l'interpréteur (≈ 3 j).
2. Mot-clé `spawn`, type `chan`, send/recv/close dans lexer/parser/checker (≈ 3 j).
3. Règles ownership (move dans spawn/send) (≈ 3 j).
4. Interpréteur + transpileur Go (≈ 3 j), tests `-race`.
5. VM (≈ 4 j).
6. C : coopératif (≈ 5 j), pthread après le GC (≈ 5 j).
7. `select`, timeouts (≈ 3 j).

Total : ≈ 5 semaines-personne.

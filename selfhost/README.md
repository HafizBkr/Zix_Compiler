# selfhost/ — Zix écrit en Zix

`zix.zix` est un interpréteur complet de Zix, écrit en Zix :

```bash
zix selfhost/zix.zix <programme.zix> [arguments...]
```

| Fichier | Rôle |
|---|---|
| `zix.zix`  | l'interpréteur : lexer → parseur + résolveur → évaluateur |
| `demo.zix` | petit programme invité (fib, factorielle, FizzBuzz) |
| `full.zix` | banc d'essai des cas limites (closures, erreurs, imports…) |
| `lib.zix`  | module importé par `full.zix` |

## Garantie

`go test -run TestSelfHosting .` exécute chaque exemple du dépôt avec
l'interpréteur natif **et** avec `zix.zix`, et exige une sortie identique
octet par octet (messages d'erreur et numéros de ligne compris).

## Conception

- **Valeurs invitées = valeurs hôtes** : tableaux, maps, nombres, chaînes sont
  ceux de l'hôte, donc `push`, `==`, `%`, l'indexation, les erreurs ont la même
  sémantique par construction. Structs = maps marquées `__struct` ; closures =
  `[FN_TAG, nœud, portée]` ; emprunts = `{__ref, __f, __s, __mut}`.
- **Résolveur statique** : à l'analyse, chaque variable devient
  (profondeur, emplacement). Une portée d'exécution est un tableau
  `[parent, v1, v2, …]` ; les globales vivent dans `G`. Les portées s'ouvrent
  exactement comme dans l'hôte (fonction, `for`, `try`/`catch`, et tout bloc qui
  déclare quelque chose).
- **Super-instructions** : `locale ⊕ constante` et `locale ⊕ locale` sont un
  seul nœud.
- **Erreurs** : l'invité lève des erreurs hôtes (`raise`) ; le `try`/`catch`
  invité repose sur celui de l'hôte, et la ligne affichée est celle du
  programme invité.

## Limites

- Pas d'analyse statique : `zix.zix` exécute des programmes que le Zix natif a
  déjà validés (types + ownership).
- La résolution statique suppose qu'une variable est déclarée avant d'être
  utilisée. Ce n'est pas une restriction en pratique : le checker natif impose
  déjà cette règle (une closure qui lit une variable déclarée plus loin est
  refusée avec `undefined identifier`).
- Surcoût ≈ 37× à 58× par rapport à l'interpréteur natif.

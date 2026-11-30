# selfhost/ — Zix écrit en Zix

`zix.zix` est un interpréteur complet de Zix, écrit en Zix, qui **vérifie**
aussi les programmes (types + ownership) avant de les exécuter :

```bash
zix selfhost/zix.zix <programme.zix> [arguments...]
zix selfhost/zix.zix -check <programme.zix>      # analyses seules
zix selfhost/zix.zix -check selfhost/zix.zix     # il se vérifie lui-même
zix selfhost/zix.zix selfhost/zix.zix demo.zix   # il s'exécute lui-même
zix selfhost/zix.zix -go prog.zix                # il compile en Go (comme zix -go)
```

| Fichier | Rôle |
|---|---|
| `zix.zix`  | l'interpréteur : lexer → parseur + résolveur → analyses → évaluateur |
| `check.zix` | les analyses statiques en Zix : types, puis ownership |
| `gogen.zix` | le compilateur Zix → Go en Zix (même code que le compilateur natif) |
| `errors/`  | corpus de programmes invalides (chaque message d'erreur) |
| `demo.zix` | petit programme invité (fib, factorielle, FizzBuzz) |
| `full.zix` | banc d'essai des cas limites (closures, erreurs, imports…) |
| `lib.zix`  | module importé par `full.zix` |

## Garantie

- `TestSelfHosting` : chaque exemple du dépôt, exécuté par l'interpréteur natif
  et par `zix.zix`, donne une sortie identique octet par octet.
- `TestSelfHostedDiagnostics` : chaque programme de `errors/` est refusé par
  `zix.zix` avec exactement les erreurs du Zix natif (texte, ordre, lignes).
- `TestBootstrap` : `zix.zix` valide son propre source et s'exécute lui-même.
- `TestVMSelfHosting` : tout cela fonctionne aussi sur la VM bytecode.
- `TestSelfHostedGoCodegen` : `gogen.zix` produit exactement le Go du
  compilateur natif, pour chaque programme et pour `zix.zix` lui-même.
- `TestCompilerFixpoint` : `zix.zix` compilé se recompile ; le résultat,
  compilé à son tour, reproduit le même code (point fixe du bootstrap).

Ces tests savent échouer : désactiver une règle de `check.zix` fait échouer
le fichier du corpus correspondant.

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

- Comme le parseur natif, seule la **première** erreur de syntaxe est signalée
  (mêmes messages et lignes que le natif, vérifiés par le corpus `errors/s_*`).
- La résolution statique suppose qu'une variable est déclarée avant d'être
  utilisée. Ce n'est pas une restriction en pratique : le checker natif impose
  déjà cette règle (une closure qui lit une variable déclarée plus loin est
  refusée avec `undefined identifier`).
- Surcoût ≈ 37× à 58× par rapport à l'interpréteur natif (2 à 3× moins sur la
  VM : `zix -vm selfhost/zix.zix …`).

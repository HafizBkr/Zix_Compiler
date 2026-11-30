# Génériques et interfaces

## Constat
Zix a des méthodes (`func (r T) m()`, y compris sur types natifs) et un `type_name` dynamique, mais ni génériques ni interfaces déclarées. Le checker (`checker/`) ne peut donc pas typer une fonction « pour tout T ».

## Syntaxe proposée (style Go)
```zix
interface Afficheur { afficher() string }

func max[T Ordonne](a T, b T) T { if a > b { return a; } return b; }

type Pile[T] struct { items []T }
func (p Pile[T]) taille() int { return len(p.items); }
```
- `interface` = ensemble de signatures de méthodes ; satisfaction **structurelle** (comme Go), sans `impl`.
- Contraintes : une interface sert de contrainte (`[T Afficheur]`) ; quelques contraintes prédéfinies (`Ordonne`, `Egal`).
- Appel : inférence des arguments de type depuis les paramètres, `max[int](1, 2)` explicite en secours.

## Checker
1. Parser : `[...]` après le nom de fonction/type ; nœud `TypeParams` dans l'AST.
2. Types : un `TypeParam` (variable de type) et un type `Interface` dans `types/`.
3. Vérification du corps générique **une seule fois**, avec T opaque : seules les opérations autorisées par sa contrainte sont permises.
4. À chaque appel : unification des types d'arguments, puis contrôle que le type concret possède les méthodes de la contrainte (via la table des méthodes déjà utilisée par le dispatch).
5. Ownership : T est supposé Move dans le corps générique (cas le plus restrictif) sauf contrainte `Copy` ; à l'instanciation on réutilise les règles du type concret.

## Backends
- **Interpréteur, VM, selfhost** (typage dynamique) : rien à l'exécution. Les paramètres de type sont effacés ; un appel de méthode d'interface est le dispatch existant par type dynamique (`func (r T) m()`).
- **Transpileur Go** : monomorphisation (`max_int`, `max_string`) ou génériques Go natifs (Go 1.18+), plus simple et lisible ; les interfaces Zix deviennent des `interface` Go.
- **Transpileur C** : monomorphisation obligatoire (copies `max__int`) ; le dispatch d'interface passe par une vtable ou un `switch` sur le tag de type quand les valeurs sont déjà étiquetées par `zrt.c.in`.
- Valeur d'interface (`var a Afficheur = x`) : paire (tag, valeur) ; en C, une struct « fat pointer ».

## Étapes
1. `interface` + satisfaction structurelle dans le checker, backends dynamiques inchangés (≈ 3 j).
2. Tests croisés sur les 5 moteurs (`main_test.go`) (≈ 1 j).
3. Syntaxe `[T]` : parser/AST (≈ 2 j).
4. Checker générique : unification, contraintes (≈ 5 j).
5. Monomorphisation Go puis C (≈ 4 j).
6. Interaction ownership + doc LANGUAGE.md (≈ 2 j).

Total : ≈ 3 semaines-personne ; risque principal : l'inférence de types.

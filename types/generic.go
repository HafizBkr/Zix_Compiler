package types

import "strings"

// Types génériques : `Pile[int]`, `Paire[string, array[int]]`. Les arguments
// de type ne servent qu'à la vérification ; ils sont effacés à l'exécution.

// SplitType découpe un type composé `Nom[A, B]` en son nom et ses arguments
// (virgules de premier niveau seulement). ok est faux pour un type simple.
func SplitType(t string) (base string, args []string, ok bool) {
	i := strings.IndexByte(t, '[')
	if i <= 0 || !strings.HasSuffix(t, "]") {
		return t, nil, false
	}
	base, inner := t[:i], t[i+1:len(t)-1]
	depth, start := 0, 0
	for k := 0; k < len(inner); k++ {
		switch inner[k] {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(inner[start:k]))
				start = k + 1
			}
		}
	}
	args = append(args, strings.TrimSpace(inner[start:]))
	return base, args, true
}

// JoinType écrit `Nom[A, B]` (ou `Nom` sans argument).
func JoinType(base string, args []string) string {
	if len(args) == 0 {
		return base
	}
	return base + "[" + strings.Join(args, ", ") + "]"
}

// Subst remplace, dans le type t, chaque paramètre de type params[k] (mot
// entier) par args[k] ; un argument manquant devient Unknown.
func Subst(t string, params, args []string) string {
	if len(params) == 0 || t == "" {
		return t
	}
	var b strings.Builder
	for k := 0; k < len(t); {
		if !isIdentByte(t[k]) {
			b.WriteByte(t[k])
			k++
			continue
		}
		j := k
		for j < len(t) && isIdentByte(t[j]) {
			j++
		}
		word := t[k:j]
		for n, p := range params {
			if p == word {
				word = string(Unknown)
				if n < len(args) && args[n] != "" {
					word = args[n]
				}
				break
			}
		}
		b.WriteString(word)
		k = j
	}
	return b.String()
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// HasUnknown : le type contient-il une partie inconnue (paramètre non lié) ?
func HasUnknown(t string) bool {
	return strings.Contains(t, string(Unknown)) || strings.Contains(t, "type:")
}

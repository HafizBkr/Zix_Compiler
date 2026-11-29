#!/usr/bin/env bash
# Benchmark Zix vs C / Go / Rust sur un workload identique (fib récursif).
# Usage : ./bench/run.sh [N]      (défaut N=30)
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$DIR/.." && pwd)"
N="${1:-30}"

# Tout ce qui est généré (sources natives + binaires) va dans build/ pour ne pas
# transformer bench/ en package Go et casser `go build ./...`.
OUT="$DIR/_build"; mkdir -p "$OUT"

echo "Compilation..."
( cd "$ROOT" && go build -o "$OUT/zix" . )

# --- Génère les sources pour fib(N) ---
cat > "$OUT/fib.c" <<EOF
#include <stdio.h>
long fib(long n){ if(n<2) return n; return fib(n-1)+fib(n-2); }
int main(){ printf("%ld\n", fib($N)); return 0; }
EOF
cat > "$OUT/fib_bench.go" <<EOF
package main
import "fmt"
func fib(n int) int { if n < 2 { return n }; return fib(n-1) + fib(n-2) }
func main(){ fmt.Println(fib($N)) }
EOF
cat > "$OUT/fib.rs" <<EOF
fn fib(n:i64)->i64{ if n<2 {n} else {fib(n-1)+fib(n-2)} }
fn main(){ println!("{}", fib($N)); }
EOF
cat > "$OUT/fib.zix" <<EOF
func fib(n int) int {
  if n < 2 { return n; }
  return fib(n - 1) + fib(n - 2);
}
print(fib($N));
EOF

gcc -O2 "$OUT/fib.c" -o "$OUT/fib_c"
go build -o "$OUT/fib_go" "$OUT/fib_bench.go"
HAVE_RUST=0
if command -v rustc >/dev/null 2>&1; then
  rustc -O "$OUT/fib.rs" -o "$OUT/fib_rust" 2>/dev/null && HAVE_RUST=1
fi

# Backends natifs de Zix : transpiler vers Go et vers C, puis compiler.
"$OUT/zix" -go "$OUT/fib.zix" > "$OUT/fib_tr.go" 2>/dev/null \
  && go build -o "$OUT/fib_zixgo" "$OUT/fib_tr.go"
"$OUT/zix" -c "$OUT/fib.zix" > "$OUT/fib_tr.c" 2>/dev/null \
  && gcc -O2 "$OUT/fib_tr.c" -o "$OUT/fib_zixc"

# run <label> <cmd...> : meilleur temps + RSS sur 3 exécutions
run() {
  local label="$1"; shift
  local best=999999 rss=0 e m
  for _ in 1 2 3; do
    read e m < <(/usr/bin/time -f "%e %M" "$@" 2>&1 >/dev/null)
    if awk "BEGIN{exit !($e < $best)}"; then best=$e; rss=$m; fi
  done
  printf "%-14s %9ss  %9s KB\n" "$label" "$best" "$rss"
}

echo
echo "Workload : fib($N)   (temps = meilleur sur 3, RSS = pic mémoire)"
echo "--------------------------------------------------"
run "C (-O2)"        "$OUT/fib_c"
run "Zix→C (gcc-O2)" "$OUT/fib_zixc"
[ "$HAVE_RUST" = 1 ] && run "Rust (-O)"   "$OUT/fib_rust"
run "Go"             "$OUT/fib_go"
run "Zix→Go (natif)" "$OUT/fib_zixgo"
run "Zix (interp)"   "$OUT/zix" "$OUT/fib.zix"

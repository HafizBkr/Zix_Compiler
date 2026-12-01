# Zix Compiler

Zix is a small programming language and its reference implementation, written in
Go. Design goal: **a syntax as easy to read as Go, with an ownership discipline
inspired by Rust** (moves and borrows, no *lifetimes*), checked at compile time.

The pipeline is connected end to end; all backends consume the same AST:

```
source -> Lexer -> Parser -> AST -> TypeCheck -> OwnershipCheck -+-> Interpreter (default)
                                                                 +-> bytecode -> VM (-vm)
                                                                 +-> Go / C transpilers
```

French README: [README.md](README.md). Language reference:
[docs/LANGUAGE.en.md](docs/LANGUAGE.en.md) (French: [docs/LANGUAGE.md](docs/LANGUAGE.md)).

## Install

Requirements: **Go 1.23 or later**; **gcc** (or clang) only to compile to C
(`-build -c`).

```bash
git clone https://github.com/HafizBkr/Zix_Compiler.git && cd Zix_Compiler
go build -o zix .                    # then: ./zix examples/demo.zix
./zix -build -c prog.zix -o prog     # native executable via gcc
```

Testing Zix? Read [TESTER.md](TESTER.md): what to try and how to report a
problem.

```bash
make install          # builds `zix` and installs it into ~/.local/bin
#   or manually:
go build -o zix . && cp zix ~/.local/bin/
```

Make sure the install directory is in your `PATH`, then:

```bash
zix script.zix   # run a script   ·   zix   # REPL
```

## Quick examples

```zix
// Variables, functions, loops
var nums = [10, 20, 30];
func add(x int, y int) int { return x + y; }
var total = 0;
for n in nums { total = add(total, n); }
print(total);               // 60

// Structs, enums, maps
struct Token { kind, value }
var t = Token { kind: "INT", value: "42" };
enum TokenKind { INT, PLUS }
var m = map();
put(m, "var", "VAR");
print(get(m, "var"));       // VAR

// Error handling and modules
try { print(int("abc")); } catch e { print("ignored:", e); }
// import "mathlib.zix";
```

Ownership and borrows:

```zix
var s = [1, 2, 3];     // array: single owner
var t = s;             // ownership MOVED from s to t
print(s);              // ERROR: s has been moved (clone(s) keeps a copy)

struct P { name string, age int }
func show(p P) { print(p.name); }         // only reads p: borrowed
var p = P{name: "Ann", age: 3};
show(p);
show(p);                                  // fine: p was only borrowed
func incr(n ref mut int) { n += 1; }      // explicit mutable borrow
```

Strings, ints, floats and bools are copied freely.

## Four execution backends

Each backend covers the whole language and produces the same output as the
interpreter (checked on every example of the repository by `TestVMParity`,
`TestGoBackendParity` and `TestCBackendParity`).

| Backend | Command | `fib(30)` |
|---|---|---|
| Interpreter (default) | `zix prog.zix` | 0.35 s |
| Bytecode VM | `zix -vm prog.zix` | 0.25 s |
| Go | `zix -go prog.zix` (prints the source), `zix -build prog.zix -o prog` | 0.06 s (dynamic) |
| C | `zix -c prog.zix` (prints the source), `zix -build -c prog.zix -o prog` (needs gcc) | 0.024 s (dynamic), 0.008 s (typed) |

The two transpilers have a typed mode (native Go / C, fastest, used when the
program can be translated faithfully) and a dynamic mode that covers everything
on top of a runtime (`zrt` in Go, `zrt.c` in C).

Other tools: `-fmt`, `-tokens`, `-ast`, `-check`, `-drops`, `-bytecode` (see
the language reference, section 13).

## Self-hosting

The Zix interpreter, its static analyses (type check and ownership) and a
Zix-to-Go compiler are written in Zix itself, in [`selfhost/`](selfhost/):

```bash
zix selfhost/zix.zix examples/showcase.zix                # Zix running Zix
zix selfhost/zix.zix -check selfhost/zix.zix              # checks its own source
zix selfhost/zix.zix selfhost/zix.zix selfhost/demo.zix   # Zix -> Zix -> Zix
```

`selfhost/gogen.zix` (Zix to Go compiler) reaches a bootstrap fixed point
(`TestCompilerFixpoint`). See [selfhost/README.md](selfhost/README.md).

## Memory model: an honest note

By default (strict mode), every non-copy value — array, map, struct,
closure — has a single owner (strings are immutable and copied); a function
that only reads a parameter borrows it: the compiler rejects use after move, conflicting
mutable borrows, and stored or returned borrows, and copies (instead of
sharing) when the type is not known. The **C binary has no garbage collector**:
memory is freed by code inserted at compile time (checked with
AddressSanitizer). The interpreter, VM and Go binary run on Go's garbage
collector. A `// zix:shared` line keeps the former shared mode (reference
counting in the C binary; cycles are not freed there). Details:
[docs/LANGUAGE.en.md](docs/LANGUAGE.en.md), "Unique ownership".

## Editor support and tests

- VS Code: syntax highlighting and a minimal language server (`zix-lsp`,
  diagnostics and completion) in [`editors/vscode/`](editors/vscode/).
- Tests: `go test ./...`

## License

Zix is released under the MIT License: see [LICENSE](LICENSE).

# Release notes — Zix

The complete history (from v0.1.0) is in French: [RELEASE_NOTES.md](RELEASE_NOTES.md).

## v2.1.0 (in progress)

### Latest changes (December 1 – 3)

**Language**

- **Generic structs**: `struct Pile[T] { items array[T] }`, values `Pile[int]{items: [1, 2]}`, methods `func (p Pile[T]) taille() int`, number of type arguments checked (native and `check.zix`).
- **Return required**: a function or lambda that declares a return type must end every path with `return`, `raise`, `exit` or a `while true` without `break` (an `if` / `else`, a `switch` with `default`, a `try` / `catch` or an exhaustive `match` whose branches all do so also count). Otherwise: `missing return: f must return int on every path`. It used to return `null` silently (#2).
- **Call depth**: at most 16,384 nested calls, main program included, on every engine (interpreter, VM, typed and dynamic Go, typed and dynamic C). Beyond that, `stack overflow (too much recursion)` can be caught with `try`. The interpreter and the Go binary died with a fatal Go error, the C binary crashed on a recursive lambda, and the limit varied with the engine and even with the presence of a `try` in the file (#4, #5).
- **Shorter error stacks**: past 20 lines, the 10 deepest calls, `... (N more calls)`, then the 10 outermost (instead of 16,384 lines), same format everywhere.
- **Integers**: `json_parse` reads numbers exactly (an integer that fits in an `int` is no longer rounded, a larger one becomes a `float` instead of a corrupted value); `int(1e21)` is an error; integer arithmetic wraps around as in Go (`9223372036854775807 + 1` is `-9223372036854775808`), identically on every engine, and documented (#6).
- `input()` shows the question first: `print` output is flushed before each read.

**Fixes**

- VM: a function ending with `if … { return; }` silently stopped the whole program when the condition was false (#2).
- `sort` on a mixed array (`[3, "a", 1.5]`): catchable error instead of a Go panic (interpreter, VM, Go binary); the C binary returned the array unsorted or crashed (#3).
- Typed C binary: a function named like a C reserved word (`double`, `int`, `printf`…) did not compile; such a program now uses dynamic mode.
- C binary: compiled with `-fwrapv` (defined integer overflow, no measurable cost); `minint / -1` no longer crashes.

**Performance**

- Typed Go binary: programs that divide are about 2× faster (the call stack is read from the Go stack when an error occurs instead of being maintained on every call). The depth check costs about 25% on `fib` (typed and dynamic Go); nothing for the interpreter, the VM and C.

**Playground and site**

- Playground: interactive `input()`; code below the visible height of the editor is no longer hidden; cursor always visible; Ctrl+Enter does nothing while a program runs; a fresh worker for each run.
- Site: header fixed at the top (navigation and language always reachable); the language button works after clicking a section and the docs switch language; link to the GitHub repository; GoatCounter visit statistics (no cookie) and count of solved challenges.
- Site: "What's new" window (this one) for each new release-notes entry, in French and English; thin scrollbars; site files are no longer served from an old cache.
- Documentation: standard library as tables (FR/EN), generic structs section, 64-bit integers, required return and call depth.
- MIT license.

### Test report: messages, checks, library (December 3)

The large test report #7, handled in full, on every engine (interpreter, VM, Go, C, `zix.zix`).

**Language**

- **Calling a value**: `adder(5)(10)`, `ops[0](7)` (it was "only a function name can be called").
- **Recursive lambda**: `var fact = func(n) { … fact(n - 1) … };` sees its own name.
- **Bare block** `{ … }` (a scope) and `/* … */` **comments**.
- **Scientific literals**: `1e20`, `2.5e-3`, `1E3`.
- **Array concatenation**: `[1, 2] + [3]`.
- **`equal(a, b)`**: deep equality; `==` still compares the identity of arrays, maps and structs (documented).
- `min`, `max` and `sort` accept floats (`int` and `float` mixed).

**Stricter errors**

- `slice` out of bounds, `chr` of an invalid code and `format` with a number of arguments different from the number of `{}` are errors (the result used to be silently truncated, garbled or incomplete).
- The checker rejects: a `struct`, variable or function declared twice in the same scope, a duplicate enum variant, an unknown field of a known struct, `for` over a number, and an argument that does not satisfy the interface constraint of a generic function.
- Ownership: a global passed to a function that keeps it was copied instead of moved when the parameter had the same name.

**Messages**

- Unterminated string, `f"…"` or comment: the opening line (instead of the end of the file). Unclosed brace: "expected '}' at end of block (opened on line N)". `import` of a missing file: "cannot import "x.zix": file not found".
- Lowercase type names in errors (`int`, `string`, `array`… instead of `INTEGER`, `STRING`…), identical on every engine.
- VM: the name of the called function in "… is not a function" (instead of the value).
- `zix -fmt` keeps the space in `- -5` (otherwise `--`).
- Go binary (`zix -build`): the stack of an uncaught error gives the line of every call and names lambdas (`in f, line 7`), like the other engines; only the deepest function had its line (#8).

**Documentation**

- §9 fixed: strings are copied, a returned `ref` parameter gives a copy.
- Documented: `;` optional at the end of a line, true and false values in `if` (false: `false`, `null`, `0`), `m[k]` (error) and `get` (`null`) for a missing key, `1.0 / 0.0` (error) and `sqrt(-1.0)` (`NaN`), printing of large floats (`1e+20`), redeclarations.

**Updates**

- `zix -update` downloads the latest published version, checks its SHA-256 fingerprint and replaces the executable in place (on Windows too, where a running `.exe` cannot be overwritten), then shows the title of what's new and the link to the release notes.
- `zix -version` tells whether a newer version is published. Zix only contacts the site for these two commands; offline, `-version` stays silent.
- Running the install command again on an existing installation prints "Updated: old → new" (or "Already up to date") instead of "Installed".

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

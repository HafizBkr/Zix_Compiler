# Testing Zix

Thanks for testing Zix! This page tells you how to get it, what to try in half
an hour, what is known not to work, and how to report a problem. *(Version
française : [TESTER.md](TESTER.md).)*

## 1. Try it right away, or install it (2 minutes)

**Without installing anything**: the playground, @SITE_URL@/play/, runs Zix in
your browser (interpreter, virtual machine, check, generated C and Go). A
"Share" link keeps your program.

**Install** (a single file, `zix`, that holds all four modes):

```bash
curl -fsSL @SITE_URL@/install.sh | sh        # Linux, macOS
```

```powershell
irm @SITE_URL@/install.ps1 | iex             # Windows (PowerShell)
```

Or download the binary for your system from @SITE_URL@/#installer. Then:

```bash
zix -version
zix hello.zix
```

**Update**: `zix -version` tells whether a new version is published,
`zix -update` installs it (running the install command again works too).
Before a bug report, update and give the output of `zix -version`.

For native executables: **Go 1.23+** (`zix -build`) and **gcc** or clang
(`zix -build -c`, Linux and macOS). The interpreter and the virtual machine
need nothing else.

## 2. What to try (30 minutes)

1. **Read** the beginning of [docs/LANGUAGE.en.md](docs/LANGUAGE.en.md)
   (variables, functions, structs, loops).
2. **Write a small program** of your choice: a word counter, a to-do list, a
   guess-the-number game (`input()`, `random_int(n)`), a computation over an
   array of structs.
3. **Run it four ways** and check that the output is identical:
   ```bash
   zix prog.zix                       # interpreter
   zix -vm prog.zix                   # virtual machine
   zix -build prog.zix -o prog_go && ./prog_go        # binary via Go
   zix -build -c prog.zix -o prog_c && ./prog_c       # binary via gcc
   ```
4. **Make mistakes on purpose**: unknown variable, wrong argument type, using a
   list after giving it away (`var b = a; print(a)`). Is the message clear? Is
   the line right?
5. **The memory model**: a function that reads a parameter borrows it;
   `ref mut` to modify the caller's variable; `clone(x)` to copy. Did it get in
   your way? Where?
6. **Types**: typed arrays and maps (`array[int]`, `map[string, int]`), generic
   structs (`Stack[T]`), enums with data and `match`, `Option` / `Result` (`lookup`, `parse_int`). See
   [docs/LANGUAGE.en.md](docs/LANGUAGE.en.md#typed-arrays-array-t). Do type
   errors show up in the right place?

## 3. What we want to know

- What **blocked** or **surprised** you (even if it is not a bug).
- An **incomprehensible** error message.
- A **different output** between `zix`, `-vm`, `-build` and `-build -c`.
- A **crash** (panic, segfault, "internal error").
- What you **missed** in the language or the library.

## 4. Report a problem

Go to @FEEDBACK_URL@ (the site's "Give feedback" button) with:

- the output of `zix -version` and your system;
- the **shortest program** that shows the problem (in the playground, "Share"
  gives you a link);
- the command you ran, what was printed, and what you expected.

## 5. Known limitations

- Type parameters can have a constraint only on functions
  (`func f[T Printable]`), not on generic structs (`struct Stack[T]`).
- No package manager nor debugger yet.
- `t[f()] += 1` is rejected (the index would be evaluated twice).
- The language server (VS Code, `editors/vscode/`) only does diagnostics and
  completion.
- The C binary needs gcc (or clang), on Linux and macOS (not on Windows yet);
  `https` goes through libcurl if it is installed. Its regular expressions are
  POSIX and its Unicode upper / lower case is limited to the Latin, Greek and
  Cyrillic alphabets (see
  [docs/LANGUAGE.en.md](docs/LANGUAGE.en.md#13-tools-and-backends)).
- A task (`spawn`) still running when `main` ends is stopped, as in Go.

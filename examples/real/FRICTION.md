# Zix dogfooding: friction log

Tools written: `report.zix` (recursive dir scan, word stats, report.json) and `todo.zix` (CLI persisted in todo.json).
Both give identical output on the interpreter and on `-vm` (tested on `examples/` and a 111-file tree for report; add/list/done/remove/error paths for todo).
Tested with the Zix v1.10 sources (branch `zix-v1.7`; this worktree's `main` base predates the language, so I built from that branch).

## 1. `ref mut` array passed on in a recursive call: interpreter and VM disagree, both wrong in some form (blocker)
Tried: a recursive directory walker that fills an accumulator `out ref mut array`.
```zix
func fill(n int, out ref mut array) {
    out = push(out, n);
    if n > 0 { fill(n - 1, ref mut out); }
}
var a = [];
fill(2, ref mut a);
print(a);
```
- interpreter: `line 2: push expects an array as first argument, got REFERENCE`
- VM: prints `[2, 1, 0]` (what I expected)
- If you pass `out` without `ref mut` (the ownership checker accepts it): interpreter prints `[2]` (mutation silently lost), VM errors `line 2: dereference of a non-pointer`.
Workaround: return arrays and concatenate (see `collect` in report.zix). Biggest issue because it is a silent/inconsistent backend divergence on a basic pattern.

## 2. `match` / `find_all` argument order is (pattern, string), undocumented, and a swap fails silently (major)
LANGUAGE.md lists `match`, `find_all` with no signature. With UFCS `s.match(p)` is the natural call and it puts the string first.
```zix
print(match("hello.zix", "\\.zix$"));      // false, no error
print(find_all("a.b.c", "[a-z]+"));        // []  , no error
```
Expected: documented order, or an error/UFCS-friendly order (string first like `split`, `contains`, `replace`). Note that every other string builtin takes the string first, so this is inconsistent.

## 3. Missing basics: `starts_with`, `ends_with`, no way to tell file from directory (major)
`name.ends_with(".zix")` -> `Semantic errors: undefined function: ends_with`. Workaround: regex `match("\\.zix$", name)`. `list_dir` returns bare names only, with no is_dir/stat; I detect directories with `try { list_dir(p); is_dir = true } catch e {...}` (using an exception for control flow, and this also hides real permission errors). Also missing: `string.index_of`, `str.trim_prefix`, file append, `mkdir`, reading stdin lines for tools (`input` exists only interactively?), env/exit-code of `exec`.

## 4. No sort with comparator / sort-by-key; maps cannot be iterated by value order (major)
Top-10 words needed "sort map entries by count". `sort` only sorts natural order. Workaround: 10x selection scan over `keys(freq)` with a `used` map (O(10n), ugly). Expected: `sort(arr, func(a, b) {...})` or `sort_by`.

## 5. Move semantics: easy to trip, and `ref mut` call-site syntax is non-obvious (major)
- Calling `collect(root, files)` where the param is `ref mut array` is rejected with `use of 'files' after it was moved` - the message points at the later use and never says the call needed `ref mut files`.
- After `report["top_words"] = top` (moving into a map), reading `top` is an error; I had to reorder code so the printing happens before building JSON. Reasonable per the model, but there is no cheap "clone"/copy builtin (no `copy(arr)`), so the only way to keep both is to rebuild.
- `func f(s string)` called as `f(q)` moves `q`; every helper over a string needs `ref string`. For scripting this makes everyday helpers verbose. (`len(tasks)` etc. on builtins do not move, so builtins and user functions behave differently.)

## 6. Caught error messages carry a baked-in `line N:` prefix (minor)
```zix
try { raise("boom"); } catch e { print(e); }   // prints "line 6: boom"
```
For user-raised errors in a CLI I want to print just `boom`. The line is part of the string, so I cannot strip it cleanly, and it names the raise site (not the user's input). My todo CLI prints `error: line 39: no task #9 (have 2)`. Expected: error value with separate message/line fields, or raise without prefix.

## 7. Uncaught runtime errors give no file or stack (minor)
`line 17: list_dir: open /nonexistent: no such file or directory` - which file (imports)? which call chain? Static errors likewise only have `line N`, no column or filename.

## 8. Structs do not serialize: manual struct <-> map conversion for JSON (minor)
`json_str(task)` is not usable for structs, so `load`/`save` hand-copy every field both ways. Also `json_str` output is compact with keys sorted alphabetically (no pretty-print option, original insertion order lost), so `report.json` / `todo.json` are not human-friendly. `Task{text: m["text"], done: m["done"]}` has no type check on JSON values.

## 9. `push` returns the array and is not in-place (minor)
`var a = [1]; push(a, 2); print(a);` prints `[1]` on both backends: the statement silently does nothing, no warning (unused result). Inconsistent with `put(m, k, v)` which mutates a map; you must write `a = push(a, x)`. Easy to forget, no warning for an unused result.

## 10. `for x in arr` over a struct array does not move it, but passing to a function does (minor, confusing)
Consistency of the checker is hard to predict without trying; I learned by compile errors.

## What worked well
- Static checks (`undefined function`, use-after-move) caught mistakes before run, with line numbers.
- UFCS (`x.f()`) reads nicely; `format`, `join`, `slice`, `sort`, `json_*`, `read_lines`, `list_dir`, `exists` covered most needs; no extra imports.
- try/catch with `raise` made CLI input validation easy; `switch` with string cases is clean.
- Interpreter and VM matched on every program except the `ref mut` recursion case (#1); the VM was fast enough (111 files / 19k lines in ~0.18 s).

# The Zix language — reference guide

Zix is a small language that is **as readable as Go** with **Rust-like safe memory
management** (ownership + move, without a garbage collector), and that can be used
as a **scripting language** (REPL, standard library, JSON, etc.).

> Note: memory is freed without a garbage collector by the C binary (see
> "Unique ownership"); the interpreter, VM and Go binary run on Go's garbage
> collector, their host language.

- [1. Getting started](#1-getting-started)
- [2. Types and literals](#2-types-and-literals)
- [3. Variables and scopes](#3-variables-and-scopes)
- [4. Operators](#4-operators)
- [5. Control flow](#5-control-flow)
- [6. Functions and lambdas](#6-functions-and-lambdas)
- [7. Collections](#7-collections)
- [8. Structs and enums](#8-structs-and-enums)
- [9. Memory: ownership, move, borrows, drop](#9-memory-ownership-move-borrows-drop)
- [10. Error handling](#10-error-handling)
- [11. Modules](#11-modules)
- [12. Standard library](#12-standard-library)
- [13. Tools and backends](#13-tools-and-backends)

---

## 1. Getting started

```zix
// hello.zix
print("Hello, Zix!");
```

```bash
zix hello.zix          # run (interpreter)
zix                    # interactive REPL
```

Executable script (Unix) thanks to the *shebang*:

```zix
#!/usr/bin/env zix
print("executable script");
```

```bash
chmod +x script.zix && ./script.zix
```

A statement ends with `;`, which may be left out at the end of a line
(`var x = 1` then `print(x)` on the next line). Two statements on the same
line are still separated by `;`. Comments are written `// …` up to the end of
the line, or `/* … */` over one or several lines (not nested; a `/*` without
`*/` is the error `unterminated comment`).

---

## 2. Types and literals

| Type     | Example                | Memory semantics   |
|----------|------------------------|--------------------|
| `int`    | `42`, `-7`             | copied (Copy)      |
| `float`  | `3.14`, `2.0`, `1e20`, `2.5e-3` | copied (Copy) |
| `bool`   | `true`, `false`        | copied (Copy)      |
| `string` | `"hi"`                 | copied (immutable) |
| `array`  | `[1, 2, 3]`            | **moved (Move)**   |
| struct   | `Point{x: 1, y: 2}`    | **moved (Move)**   |

Strings support the escape sequences `\"`, `\n`, `\t`, `\r`, `\\`.

**Formatted strings**: `f"…"` inserts the value of expressions between braces
(like `str(…)`):

```zix
var name = "Zix";
var age = 36;
print(f"{name} is {age}, next year {age + 1}.");   // Zix is 36, next year 37.
print(f"{{braces}}");                              // {braces}
```

An expression between braces cannot contain a quote: use a variable for a
string.

**Floats**: a literal with an exponent (`1e20`, `2.5e-3`, `1E3`) is a
`float`. When printed, a very large or very small float is written with an
exponent, as in Go: `print(1e20)` prints `1e+20`; `1e-7` prints `1e-07`.

Mixed arithmetic: an `int` is promoted to `float` when combined with a `float`
(`7 / 2` gives `3`, `7.0 / 2` gives `3.5`).

**Integers**: an `int` is a signed 64-bit integer, from
`-9223372036854775808` to `9223372036854775807`. As in Go or Java, arithmetic
that goes past these bounds **wraps around** without an error, identically on
every engine: `9223372036854775807 + 1` is `-9223372036854775808`. Use a
`float` for larger values. A conversion that would not fit is an error:
`int(1e21)`, `int("99999999999999999999")`.

---

## 3. Variables and scopes

```zix
var x = 10;         // inferred type
var name = "Zix";
var t array[int] = [];  // annotated type (checked, see §7)
x = x + 1;          // reassignment
x += 2;             // also -=, *=, /=, %= (on t[i] and p.field too)
x++;                // x--
```

Variables are block-scoped. A single-owner variable (array, map, struct)
becomes invalid once it has been moved (see §9). `t[f()] += 1` is rejected
(the index would be computed twice): write `var i = f(); t[i] += 1;`.

**Redeclaration**: a name can be declared only once per scope. A second
declaration (`var`, `func` or `struct` of the same name in the same scope) is
the error `x is already declared`. An inner block may shadow an outer
variable (`var x = 2;` inside an `if` or a bare block).

**Bare block**: `{ … }` on its own, as a statement, opens a scope:

```zix
var x = 1;
{
    var x = 2;      // shadows x until the end of the block
    print(x);       // 2
}
print(x);           // 1
```

---

## 4. Operators

- Arithmetic: `+` `-` `*` `/` `%`
- Comparison: `==` `!=` `<` `>` `<=` `>=`
- Logical (short-circuit): `&&` `||`
- `+` also concatenates strings, and arrays: `[1, 2] + [3]` gives
  `[1, 2, 3]` (a new array).

**Equality**: `==` compares the value of numbers, booleans and strings, but
the **identity** of arrays, maps and structs: `[1, 2] == [1, 2]` is `false`
(two distinct arrays). To compare contents, use `equal(a, b)` (deep
comparison): `equal([1, [2]], [1, [2]])` is `true`. The operands of `==` may
have different types (`1 == "1"` is `false`); `1 == 1.0` is `true`.

---

## 5. Control flow

```zix
if x > 0 {
    print("positive");
} else if x == 0 {
    print("zero");
} else {
    print("negative");
}

while x > 0 {
    x = x - 1;
}

for e in [10, 20, 30] {   // arrays
    print(e);
}
for c in "abc" {          // characters of a string
    print(c);
}

switch day {
    case "sat", "sun" { print("weekend"); }   // several values per case
    case "fri" { print("almost!"); }
    default { print("weekday"); }
}
```

**Conditions**: `if` and `while` accept a value of any type. `false`, `null`
and the integer `0` are false. Everything else is true, including `0.0`, `""`
and `[]`. To test for an empty string or array, write `len(s) == 0`.

`for` iterates over an array or a string; on another type, the checker rejects
the program (`for: int is not iterable (array or string expected)`).

`break` and `continue` work in `while` and `for`. `switch` **does not fall
through**: the first matching branch ends the switch.

---

## 6. Functions and lambdas

**Method call**: `x.f(a, b)` is the call `f(x, a, b)` (uniform call syntax). Any
function can therefore be used as a method, builtins included:

```zix
func credit(c, amount int) { c.balance = c.balance + amount; return c; }
account.credit(10).credit(5);
print("zix".upper(), [3, 1, 2].sort().len(), "a,b".split(","));
```

**Methods of a type**: `func (r Type) name(...)` attaches `name` to the type. Two
types can each have their own `show`; `x.show()` picks the method from the type
of `x` at run time (a struct, or a basic type such as `string`):

```zix
struct Point { x int, y int }
func (a Account) show() string { return a.name + ": " + str(a.balance); }
func (p Point) show() string { return format("({}, {})", p.x, p.y); }
for v in [account, Point{x: 1, y: 2}] { print(v.show()); }
func (s string) shout() string { return s.upper() + "!"; }
```

**Interfaces and generics**: an interface lists methods; a type satisfies it if
it has them all (same name, same number of parameters), without declaring it.
The methods may come from any file of the program. `implements(x, "Name")`
tests it at run time. A function may take type parameters `[T, U Constraint]`:

- the constraint is checked on every call (`int does not implement Showable`);
- an unknown interface is a syntax error;
- the checker checks `T`: `return 3` in a function returning `T` is rejected, the
  same `T` cannot receive both an `int` and a `string`, and the result type is
  the arguments' type (`first([1]) + "x"` is rejected).

```zix
interface Showable { show() string; }
func display[T Showable](v T) string { return "<" + v.show() + ">"; }
print(implements(pt, "Showable"));
```

Methods with the same name must have the same number of parameters, must not
share a name with an ordinary function, and must be declared in the same file.
On a type without that method: error `no method show for int`.

```zix
func square(n int) int {
    return n * n;
}

// anonymous function (lambda), stored or passed as an argument:
var double = func(x int) int { return x * 2; };
print(double(21));                  // 42

// higher-order functions (untyped parameters allowed):
func map_(f, arr) {
    var out = [];
    for x in arr { out = push(out, f(x)); }
    return out;
}
print(map_(func(n int) int { return n + 1; }, [1, 2, 3]));   // [2, 3, 4]
```

**Calling a value**: the result of a call, or an array element that is a
function, can be called directly. In error messages, such a call is named
`lambda`:

```zix
func adder(n int) { return func(x) { return x + n; }; }
print(adder(5)(10));                            // 15
var ops = [func(a) { return a * 2; }];
print(ops[0](7));                               // 14
// adder(1)(1, 2): lambda expects 1 argument(s), got 2
// var t = [1]; t[0](3): cannot call a value of type int
```

**Recursive lambda**: a variable's name is visible inside the lambda that
initializes it, which can therefore call itself:

```zix
var fact = func(n) { if n <= 1 { return 1; } return n * fact(n - 1); };
print(fact(5));                                 // 120
```

**Return required**: a function (or lambda) that declares a return type must
end every path with `return`, `raise(…)`, `exit(…)` or a `while true` loop
without `break`; an `if` without `else`, a `switch` without `default` or an
ordinary loop is not enough. Otherwise:
`missing return: f must return int on every path`. An exhaustive `match` whose
cases all return a value counts as terminating.

**Call depth**: at most 16,384 nested calls, main program included, on every
engine. Beyond that, the `stack overflow (too much recursion)` error can be
caught with `try`; the printed stack is shortened past 20 lines.

---

## 7. Collections

### Arrays

```zix
var a = [1, 2, 3];
print(len(a));        // 3
print(a[0]);          // 1
a = push(a, 4);       // adds an element (returns the array)
a[0] = 100;           // modifies an element in place (m["key"] = v for a map)
print(slice(a, 1, 3)); // sub-array [2, 3]
```

### Typed arrays: `array[T]`

The element type can be annotated: `array[int]`, `array[string]`,
`array[Point]`, `array[array[float]]`. Annotations are allowed on parameters,
return types, struct fields and `var`:

```zix
struct Point { x int, y int, name string }
func sum(t ref array[int]) int {
    var s = 0;
    for v in t { s = s + v; }        // v: int
    return s;
}
var c array[int] = [];
c = push(c, 4);                      // push(c, "x"): error
print(sum(ref c));
var pts array[Point] = [Point{x: 1, y: 2, name: "a"}];
print(pts[0].x + 1);                 // pts[0].x: int
```

The checker verifies literal elements, `push`, `t[i] = v`, assignments,
arguments and returns (`array[int]` does not fit `array[string]`). An untyped
`array` stays compatible with any typed array. Struct field types are checked
the same way (`p.x = "one"` is rejected if `x` is an `int`).

In strict mode a typed array is a known type: it is **moved** (pass it by `ref`
to lend it), and reading a copyable element or field (`int`, `float`, `bool`)
never copies it. Types do not change execution: they are erased after checking.

### Typed maps: `map[string, V]`

```zix
var stock map[string, int] = map();
stock["apples"] = 3;
put(stock, "pears", 5);
print(stock["apples"] + get(stock, "pears"));   // 8: values are ints
for k in keys(stock) { print(k); }              // k: string
```

The checker verifies stored values (`stock["x"] = "three"`, `put`), the type
of reads (`stock[k]`, `get`), and that keys are strings (`map[int, V]` is
rejected: Zix map keys are always strings). In strict mode, reading a copyable
value (`int`, `float`, `bool`, `string`) does not copy it.

### Maps (dictionaries)

```zix
var m = map();
put(m, "one", 1);
put(m, "two", 2);
print(get(m, "one"));   // 1
print(m["two"]);        // 2   (m["key"] = v to write)
print(has(m, "three")); // false
print(keys(m));         // ["one", "two"]
```

---

## 8. Structs and enums

```zix
struct Point {
    x int,
    y int,
}

var p = Point{x: 3, y: 4};
print(p.x, p.y);
p.x = 10;             // field assignment

enum Color {
    RED,
    GREEN,
    BLUE,
}

var c = Color.RED;
```

### Enums with data and `match`

A variant can carry data. `match` picks the branch by variant and binds its
fields:

```zix
enum Shape { Circle(r float), Rect(w float, h float), Empty }

func area(s Shape) float {
    match s {
        Circle(r) => return 3.14 * r * r;
        Rect(w, h) => { return w * h; }
        Empty => return 0.0;
    }
    return 0.0;
}

print(area(Circle(2.0)), area(Rect(2.0, 3.0)), area(Empty));
match Rect(1.0, 5.0) {
    Rect(_, h) => print("height", h),   // _: ignored field
    _ => print("something else"),       // _: any other value
}
```

- `Circle(2.0)` builds a variant; a variant without data (`Empty`) is a value.
  Each variant is a struct (`print` shows `Circle{r: 2}`).
- A case body is a block or a statement; the comma is optional.
- The compiler rejects a `match` that misses a variant (without `_`), an
  unknown variant, a wrong number of fields, a duplicate case or a case after
  `_`. The enum may be declared further down the file, or imported.
- `match(text, pattern)` (regular expressions) is still available: it is a
  `match` statement only when the word is not followed by a parenthesis.

### Generic structs

A generic struct is a **struct template**: `Stack[T]` describes a stack of `T`,
and `T` is chosen where it is used. The same code serves a stack of integers
and a stack of strings.

#### Declaring

Type parameters go in brackets, after the name:

```zix
struct Stack[T] { items array[T] }                       // one parameter
struct Pair[A, B] { left A, right B }                    // several
struct Node[T] { value T, children array[Node[T]] }      // recursive
```

#### Creating a value

| Written | Resulting type |
|---------|----------------|
| `Stack[int]{items: []}` | `Stack[int]`: argument written |
| `Pair{left: "Zix", right: 2026}` | `Pair[string, int]`: inferred from the fields |

```zix
var language = Pair{left: "Zix", right: 2026};
print(language.right + 1);           // 2027: right is an int
```

Arguments are inferred from the fields declared `T` or `array[T]`. An empty
collection (`items: []`) says nothing about `T`: then write the type,
`Stack[int]{items: []}`.

#### Adding methods

The receiver repeats the parameters; `T` can then be used in the method's
parameters and result.

```zix
func (s ref mut Stack[T]) add(x T) { s.items = push(s.items, x); }
func (s Stack[T]) size() int { return len(s.items); }

var numbers = Stack[int]{items: []};
numbers.add(3);
numbers.add(4);
print(numbers.size(), numbers);      // 2 Stack{items: [3, 4]}
```

#### Using it as a type

A generic type goes wherever a type is expected: variable, parameter, result,
field, array element.

```zix
func sum(s Stack[int]) int {
    var t = 0;
    for x in s.items { t += x; }
    return t;
}

var versions array[Pair[string, int]] = [language, Pair{left: "Go", right: 2009}];
print(sum(numbers), len(versions));     // 7 2
```

#### What the compiler checks

| Program | Error |
|---------|-------|
| `Stack[int, string]{items: []}` | `struct Stack expects 1 type argument(s) [T], got 2` |
| `Point[int]{x: 1, y: 2}` | `struct Point is not generic` |
| `Stack[int]{items: ["a"]}` | `array of int cannot contain string` |
| `sum(Stack[string]{items: ["a"]})` | `sum expects Stack[int] as argument 1, got Stack[string]` |
| `language.right + "x"` | `invalid operator '+' between int and string` |
| `struct Stack[T Printable] { ... }` | `a type parameter of a struct cannot have a constraint` |

The types of a literal's values are checked for **every** struct:
`Point{x: "a", y: 2}` is rejected if `x` is an `int`.

> **Good to know**
>
> - **No constraint** on a struct's parameters: only generic functions accept one (`func f[T Printable]`).
> - **Erased at run time**: type arguments are used for checking, then disappear. `print` shows `Stack{items: [3, 4]}`, and the four engines run the same code.

---

## 9. Memory: ownership, move, borrows, drop

Zix guarantees memory safety **at compile time**, without a garbage collector.

- **Copy** types (`int`, `float`, `bool`) and strings (immutable) are copied:
  they can be reused freely.
- **Move** types (array, map, struct, closure) have a **single owner**.
  **Moving** them (assignment, passing to a function that keeps the value)
  invalidates the source:

```zix
var t = [1, 2];
var u = t;          // t is MOVED to u
// print(t);        // COMPILE ERROR: t has been moved
print(u);           // OK
var s = "hello";
var s2 = s;         // a string is copied: s stays usable
print(s, s2);
```

### Borrows (`ref` / `ref mut`)

Borrowing a value lets you use it **without moving it**:

```zix
func length(s ref string) int {     // shared borrow (read-only)
    return len(s);
}
func clear(a ref mut array) {        // mutable borrow
    // modifies a in place
}
```


You can also borrow **an element or a field**:

```zix
func add(n ref mut int, k int) { n += k; }
var scores = [10, 20, 30];
add(ref mut scores[1], 5);           // scores = [10, 25, 30]
add(ref mut player.score, 3);
add(ref mut team[0].score, 1);
```

The element is taken out of the array (without a copy) during the statement,
then put back. As in Rust, the borrowed array or struct cannot be used
elsewhere in the same statement (`print(scores, f(ref mut scores[0]))` is
rejected), the index contains no call, and an element borrow happens in a
simple statement (`var`, assignment, call, `return`).

### Deterministic drop

An owned value is **released automatically** at the end of its scope (RAII), in
reverse order of creation. `zix -drops file.zix` traces these releases.

---

### Unique ownership (strict mode, the default)

Every non-copy value (array, map, struct, closure) has **a single
owner**: no sharing is observable between two variables (numbers, booleans and
immutable strings are copied freely). This is what lets the
C binary free memory without a garbage collector.

```zix
struct Account { name string, balance int }
func (a ref mut Account) credit(m int) { a.balance = a.balance + m; }
var a = Account{name: "zix", balance: 10};
a.credit(5);                // `ref mut` receiver: borrowed automatically
var b = clone(a);           // explicit copy: two owners
var c = a;                  // move: `a` can no longer be used
var first = accounts[0];    // taking from a container gives a copy
```

- Assigning, returning or storing a value of a known non-copy type **moves**
  it; `clone(x)` makes a deep copy.
- **Parameters are borrowed by default**: a function that only reads a
  parameter borrows it; the caller keeps its variable, without a copy. The
  parameter is taken (moved) if the function reassigns it, modifies its
  contents, returns it, stores it, passes it to a function that keeps it or
  captures it in a closure.
- When the type is not known at compile time (array element, field, untyped
  parameter, loop variable, `ref` parameter, global read from a function), the
  value is **copied** instead of shared.
- To modify a caller's value: a `ref mut` parameter (and `ref mut` method
  receiver), like `&mut` in Rust.
- A borrow (`ref x`) can be neither stored nor returned: `return ref x` or
  `var r = ref x` are rejected. A `ref` parameter returned or stored as is
  (`func f(r ref array) array { return r; }`) gives a **copy**: modifying the
  result does not touch the caller's variable.
- Closure: a variable it modifies is moved into it; a variable it reads can no
  longer be modified outside.
- `put(m, k, v)` modifies `m` in place; `push`, `send` and `spawn` take the
  values passed to them.

**Fewer copies.** The compiler skips the copy when it is invisible: a variable
of unknown type is **moved at its last use** (not copied), including in
`acc = push(acc, x)`; `s.f = push(s.f, x)` and `t[i] = push(t[i], x)` append
**in place**; `var p = t[i]` is not copied if `p` is only read afterwards and
the container `t` no longer changes — for a global container (or in top-level
code), no call (function, method, closure, `recv`, `send`, `yield`…) may
modify it while `p` exists.

**Migration.** `zix -migrate prog.zix` checks a program written before strict
mode: if it relies on sharing, a `// zix:shared` line is added at the top and
the points to port are listed. Ownership errors recall the three fixes:
`ref mut`, `clone(x)`, or `// zix:shared`.

**Shared mode.** A `// zix:shared` line in the main file (or the `-shared`
option) restores the old behaviour: structs, maps and array elements shared
between variables. `selfhost/zix.zix` uses it (its closure environments are
shared arrays).

**Memory without a garbage collector (C binary).** `zix -build -c` produces a
binary without a GC: each value is freed by its owner, at the end of its scope,
on reassignment, or when a temporary is not used; a moved variable is cleared
(no double free); if an error is caught by `try`, the values of the functions
unwound are freed. A counter is only involved for immutable or inherently
shared values (strings, closures, captured variables) — and, in shared mode,
for all values. **Cycles** (a closure capturing itself, structures referencing
each other) are freed by a synchronous cycle detector (trial deletion,
Bacon-Rajan): it only examines containers whose counter dropped without
reaching 0, never the whole heap; test with 100,000 cycles: 4.5 MB instead of
276 MB; a last pass runs when the program ends. `ZIX_LEAKS=1 ./prog` prints
the number of objects still alive at exit (0 expected; only a task cut short
by the end of `main` keeps the variables on its stack). Checked with
AddressSanitizer (no invalid access, no leak) on 24 programs. Compared to the
former GC: 1.6 to 3.5 MB of memory instead of 13 to 15 MB on the stress tests,
2 to 3× faster; `zix.zix` compiled to C checks itself in 0.05 s / 11 MB
(instead of 0.09 s / 41 MB). The other engines (interpreter, VM, Go binary)
run on the garbage collector of Go, their host language.

## 10. Error handling

### Option and Result

For an **expected** error (a conversion that may fail, a missing key), return
a value instead of raising an error: `Some(v)` or `None`, `Ok(v)` or `Err(e)`.
They are enums with data, read with `match`:

```zix
func divide(a int, b int) {
    if b == 0 { return Err("division by zero"); }
    return Ok(a / b);
}
match divide(7, 2) {
    Ok(q) => print("quotient", q),
    Err(e) => print("error:", e),
}
match parse_int("4x2") { Ok(n) => print(n), Err(e) => print("not a number") }
match lookup(stock, "kiwis") { Some(n) => print(n), None => print("missing") }
print(unwrap_or(parse_int("?"), 0));   // 0
```

| Function | Purpose |
|----------|---------|
| `parse_int(s)`, `parse_float(s)` | `Ok(number)` or `Err(message)` |
| `try_int(s)`, `try_float(s)` | `[true, number]` or `[false, message]` (no `try`) |
| `lookup(m, k)` | `Some(m[k])` or `None` if the key is missing |
| `unwrap(x)` | the value of `Some` / `Ok`; error on `None` / `Err` |
| `unwrap_or(x, default)` | the value, or `default` |
| `is_some`, `is_none`, `is_ok`, `is_err` | test the variant |

These definitions (the "prelude") are added automatically to a program that
uses one of their names; a program can define its own instead.

### try / catch

```zix
try {
    var n = int(line);        // may fail
    total = total + n;
} catch err {
    print("ignored:", err);   // err = error message; the script continues
}
```

Uncaught run-time errors report the **line** (`line 7: index out of bounds...`)
and the call stack; in a `catch`, the variable receives the bare message, without `line N:`.

To raise an error yourself:

```zix
func divide(a int, b int) int {
    if b == 0 { raise("division impossible"); }
    return a / b;
}
```

---

### Concurrency: tasks and channels

`spawn(f, args...)` runs `f(args...)` in a new task; tasks communicate through
channels: `channel()` (rendezvous) or `channel(n)` (buffer of `n` values),
`send(c, v)`, `recv(c)`, `close(c)`, and `yield()` gives way to other tasks.

```zix
func producer(c, n int) {
    for k in range(n) { send(c, k * k); }
    close(c);
}
var c = channel();
spawn(producer, c, 4);
var v = recv(c);
while v != null {                  // recv returns null once the channel is closed and empty
    print(v);
    v = recv(c);
}

var r = select([c1, c2]);          // [channel index, value]: the first ready
var numbers = channel[int](3);     // typed channel: send(numbers, "x") is rejected
func sum(c chan[int]) int { return recv(c) + recv(c); }
```

- `null` is a literal (`v == null`).
- `select(channels)` waits on several channels: the first ready in order (value
  available, or channel closed: value `null`), otherwise the first served.
- `channel[T](n)`: the checker checks `send` (value type), `recv` (result type)
  and `chan[T]` parameters; at run time, `send` checks the type too
  (`send: channel of int, got string`).

- **Cooperative, deterministic scheduling**: one task runs at a time and only
  gives way when it blocks on a channel or calls `yield()`. The output is the
  same on every run and on all 5 engines (no true multi-core parallelism).
- As in Go, the program stops when the main program finishes.
- A value sent (`send`) or passed to `spawn` is **moved** (ownership).
- Errors: `deadlock: all tasks are blocked` when no task is ready; an uncaught
  error in a task is re-raised in the main program where it waits
  (`task error: ...`), catchable with `try`.
- C backend: each task has an 8 MB reserved stack (only used as needed); an
  overflow raises `stack overflow (too much recursion)`, catchable, instead of
  crashing.

### Parallelism: `parallel_map`

`parallel_map(array, f)` computes `[f(x) for x in array]` on all the machine's
cores:

```zix
func fib(n int) int { if n < 2 { return n; } return fib(n - 1) + fib(n - 2); }
print(parallel_map([25, 26, 27, 28], fib));      // in array order
var stats = parallel_map(range(5), func(x int) { return Stat{n: x, square: x * x}; });
```

- **Deterministic**: results are in order; if several calls fail, the error
  raised is the one with the smallest index (`parallel_map: division by zero`),
  at the line of the call.
- **f must be pure**: `print`, `spawn` and channels are forbidden in it
  (`print is not allowed in a parallel function`); it may read enclosing
  variables but must not modify shared values; it returns data (no function or
  channel).
- How it runs: the interpreter, VM and Go binary use one thread per core (one
  interpreter or VM per thread); the C binary uses one process per core
  (`fork`), results coming back serialized; `selfhost/zix.zix` computes
  sequentially (same result). A nested `parallel_map` runs sequentially.
- Measured speed-up (16 × fib(27), 16 cores): interpreter ×5, VM ×6.7, Go ×5, C ×4.5.

## 11. Modules

```zix
// mathlib.zix
func cube(n int) int { return n * n * n; }
struct Vec { x int, y int }
```

```zix
// main.zix
import "mathlib.zix";
print(cube(3));               // 27
var v = Vec{x: 1, y: 2};      // imported structs are recognized
```

Imports are resolved and deduplicated at load time.

**With an alias**, the module's names (functions, variables) stay in their own
namespace and do not collide with those of the program:

```zix
import "geo.zix" as geo;
func area(c) { return c * c; }   // no conflict with geo.area
print(geo.area(2.0), geo.PI);
```

A module's structs and enums remain global.

**Packages.** `zix get <git-url> [name]` clones the repository
(`git clone --depth 1`) into `~/.zix/pkg/<name>` (the `ZIX_PATH` variable
replaces `~/.zix`; the name defaults to the repo name without `.git`) and
records it in `zix.mod` in the current directory (one `name url` line per
dependency). `zix get` with no argument installs everything listed in
`zix.mod`. An import without `.zix` names a package and loads its `main.zix`:

```zix
import "mathx" as m;      // ~/.zix/pkg/mathx/main.zix
print(m.square(4));
```

If the package is missing: `package mathx not installed (run: zix get <url>)`.
The self-hosted interpreter (`selfhost/zix.zix`) does not support packages.

---

## 12. Standard library

These functions are available everywhere, without `import`. They can also be
called as methods: `upper(s)` can be written `s.upper()`, `len(t)` `t.len()`.

### Basics

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `print(a, b, …)` | prints its arguments, separated by a space | `print("x", 1)` → `x 1` |
| `len(x)` | length of a string, an array or a map | `len([1, 2, 3])` → `3` |
| `str(x)` | converts to a string | `str(42) + "!"` → `"42!"` |
| `int(x)` | converts to an integer (a float is truncated; out of `int` range: error) | `int("12")` → `12`; `int(3.9)` → `3` |
| `float(x)` | converts to a float | `float("2.5")` → `2.5` |
| `try_int(s)`, `try_float(s)` | converts without an error: `[success, value or message]` | `try_int("12")` → `[true, 12]` |
| `range(n)`, `range(a, b)` | integers from 0 (or `a`) up to `n` (or `b`) excluded | `range(2, 5)` → `[2, 3, 4]` |
| `input()` | reads a line of input (without the newline) | `var name = input();` |
| `cli_args()` | arguments given to the program | `zix prog.zix a b` → `["a", "b"]` |
| `exit(code)` | ends the program with this code | `exit(1)` |

### Strings

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `upper(s)`, `lower(s)` | upper case, lower case | `upper("zix")` → `"ZIX"` |
| `trim(s)` | removes spaces at both ends | `trim("  zix  ")` → `"zix"` |
| `split(s, sep)` | splits into an array | `split("a,b,c", ",")` → `["a", "b", "c"]` |
| `join(t, sep)` | joins an array of strings | `join(["a", "b"], "-")` → `"a-b"` |
| `contains(s, x)` | does `s` contain `x`? | `contains("hello", "ell")` → `true` |
| `starts_with(s, p)`, `ends_with(s, p)` | starts / ends with `p`? | `ends_with("zix.zix", ".zix")` → `true` |
| `replace(s, old, new)` | replaces every occurrence | `replace("a-b-c", "-", "+")` → `"a+b+c"` |
| `repeat(s, n)` | repeats `n` times | `repeat("ab", 3)` → `"ababab"` |
| `ord(c)`, `chr(n)` | code of a character, and back (`chr` of an invalid code, negative or above `0x10FFFF`: error) | `ord("A")` → `65`; `chr(90)` → `"Z"` |
| `format(template, …)` | replaces each `{}` with an argument; there must be as many arguments as `{}`, otherwise error | `format("{} + {} = {}", 1, 2, 3)` → `"1 + 2 = 3"` |

To put variables into a text, formatted strings are often easier to read:
`f"{name} is {age}"`.

### Arrays and maps

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `push(t, x)` | returns the array with `x` at the end (reassign it) | `t = push([1, 2], 3)` → `[1, 2, 3]` |
| `slice(x, start, end)` | part of an array or a string (`end` excluded); bounds outside `0 ≤ start ≤ end ≤ len(x)` are an error, like `t[i]` | `slice([1, 2, 3, 4], 1, 3)` → `[2, 3]` |
| `reverse(x)` | reverses an array or a string | `reverse("zix")` → `"xiz"` |
| `sort(t)` | sorted array: numbers (`int` and `float` mixed) or strings; an array mixing numbers and strings is an error | `sort([3.5, -1, 2])` → `[-1, 2, 3.5]` |
| `equal(a, b)` | equality of contents (arrays, maps, structs, deep) | `equal([1, 2], [1, 2])` → `true` |
| `map()` | creates an empty map | `var m = map();` |
| `put(m, key, v)` | adds or replaces (modifies `m`) | `put(m, "a", 1);` → `m` is `{a: 1}` |
| `get(m, key)` | value of a key, `null` if it does not exist | `get(m, "a")` → `1` |
| `has(m, key)` | does the key exist? | `has(m, "z")` → `false` |
| `keys(m)` | array of the keys | `keys(m)` → `["a"]` |

Brackets do almost the same: `m["a"] = 1` and `m["a"]`. One difference:
reading `m["z"]` for a missing key is an **error** (`key not found: "z"`,
catchable with `try`), whereas `get(m, "z")` returns `null`. Use `has` or `get`
when the key may be missing.

### Math

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `abs(x)` | absolute value | `abs(-3)` → `3` |
| `min(a, b)`, `max(a, b)` | smaller, larger (numbers, `int` and `float` mixed; on a tie, the first) | `max(2, 7.5)` → `7.5` |
| `sqrt(x)`, `pow(x, y)` | square root, power (floats) | `sqrt(16)` → `4`; `pow(2, 10)` → `1024` |
| `floor(x)`, `ceil(x)`, `round(x)` | rounds down, up, to the nearest (integer) | `round(2.5)` → `3` |
| `random()` | random float, from 0 to 1 (excluded) | `random()` → `0.42…` |
| `random_int(n)` | random integer, from 0 to `n` excluded | `random_int(6) + 1` → a die |

A division by zero is an error (`division by zero`), including between
floats: `1.0 / 0.0` does not give `+Inf`. Other float computations follow
IEEE 754: `sqrt(-1.0)` is `NaN`, an overflow gives `+Inf` (`1e300 * 1e10`).

### JSON

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `json_parse(s)` | reads JSON (objects → maps; an integer that does not fit an `int` becomes a `float`) | `json_parse("{\"x\": [1, 2]}")` → `{x: [1, 2]}` |
| `json_str(x)` | writes compact JSON | `json_str(m)` → `{"a":1}` |
| `json_pretty(x)` | writes JSON indented with 2 spaces | `json_pretty(m)` |

Maps and structs become JSON objects whose keys are sorted alphabetically (not
in insertion or declaration order).

### Files and system

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `read_file(path)` | content of a file | `read_file("notes.txt")` → `"one\ntwo\n"` |
| `read_lines(path)` | lines of a file | `read_lines("notes.txt")` → `["one", "two"]` |
| `write_file(path, text)` | writes (replaces) a file | `write_file("notes.txt", "one\ntwo\n")` |
| `exists(path)`, `is_dir(path)` | exists? is a directory? (`false` if missing) | `is_dir(".")` → `true` |
| `list_dir(path)` | names inside a directory | `list_dir("d")` → `["e"]` |
| `mkdir(path)` | creates a directory (and its parents) | `mkdir("d/e")` |
| `remove(path)` | deletes (a directory with its content) | `remove("d")` |
| `getenv(name)` | environment variable (`""` if missing) | `getenv("HOME")` |
| `exec(command)` | output of a shell command (error if it fails) | `exec("echo zix")` → `"zix\n"` |
| `now()` | current time, in seconds since 1970 | `now()` → `1796225503` |
| `sleep(ms)` | waits `ms` milliseconds | `sleep(500)` |
| `http_get(url)` | content of a web page | `http_get("https://example.org")` |

### Paths and dates

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `path_join(a, b)` | joins two pieces of a path | `path_join("docs", "a.md")` → `"docs/a.md"` |
| `path_base(p)`, `path_dir(p)` | file name, parent directory | `path_dir("docs/a.md")` → `"docs"` |
| `path_ext(p)` | extension | `path_ext("docs/a.md")` → `".md"` |
| `date(ts)` | readable date (UTC) | `date(0)` → `"1970-01-01 00:00:00"` |
| `date_format(ts, fmt)` | date in the given format (UTC; `%Y %m %d %H %M %S %%`) | `date_format(0, "%d/%m/%Y")` → `"01/01/1970"` |

### Regular expressions

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `matches(s, pattern)` | does the string match the pattern? | `matches("2026", "^\\d+$")` → `true` |
| `find_all(pattern, s)` | every match | `find_all("\\d+", "a1 b22")` → `["1", "22"]` |
| `match(pattern, s)` | like `matches`, pattern first | `match("^\\d+$", "2026")` → `true` |

> `match` and `find_all` take the **pattern first**. Prefer `matches`, which
> takes the string first like the other string functions:
> `s.matches("^\\d+$")`.

### Options, types and errors

| Function | What it does | Example → result |
|----------|--------------|------------------|
| `parse_flags(args)` | reads `--name=value` and `--name`; the rest goes in `"_"` | `parse_flags(["--name=zix", "--v", "f.txt"])` → `{_: [f.txt], name: zix, v: true}` |
| `type_of(x)` | `"int"`, `"float"`, `"string"`, `"bool"`, `"array"`, `"map"`, `"struct"`, `"func"` or `"null"` | `type_of([1])` → `"array"` |
| `type_name(x)` | like `type_of`, with a struct's name | `type_name(Account{name: "z"})` → `"Account"` |
| `raise(message)` | raises an error, catchable with `try` / `catch` | `raise("oops")` |

See also: `clone` ([unique ownership](#unique-ownership-strict-mode-the-default)),
`lookup` and `parse_int` ([Option and Result](#option-and-result)), `spawn`,
`channel`, `send`, `recv`, `select` ([concurrency](#concurrency-tasks-and-channels))
and [`parallel_map`](#parallelism-parallel-map).

```zix
var data = json_parse(read_file("config.json"));
print(format("{} entries", len(keys(data))));
```

---

## 13. Tools and backends

Zix shares a single AST between four execution backends:

| Command | Backend | Characteristics |
|---------|---------|-----------------|
| `zix prog.zix`      | Interpreter (default) | full language + scripting |
| `zix -vm prog.zix`  | Virtual machine (bytecode) | full language, 1.5x to 3x faster |
| `zix -go prog.zix`  | Go transpiler (prints the source) | native speed |
| `zix -c prog.zix`   | C transpiler (prints the source) | native speed |
| `zix -build prog.zix -o prog` | native executable via Go | |
| `zix -build -c prog.zix -o prog` | native executable via gcc | |

> All four backends cover the whole language, with the same semantics and the
> same output as the interpreter. Known differences of the C backend: POSIX
> regular expressions (not RE2: `\d`, `\w`, `\s` are translated, but an
> alternation takes the longest match), upper/lower-casing of Unicode limited to
> the Latin, Greek and Cyrillic alphabets, `https` only if libcurl is installed.

**Native loops (C backend).** A numeric loop (integers, floats, booleans,
arrays of those, `int`/`float`/`bool` struct fields, `len`, `range`, `push`)
is compiled twice: as native C (`int64_t`, `double`, unboxed element reads)
and as generic code. On entry the binary checks the actual types of the
variables and that the arrays are homogeneous (cached: O(1) from one loop to
the next), then picks the version. Annotations (`array[int]`, `x float`) are
only hints; if they are wrong the generic version runs, with the same result.
Examples: sum of an `array[int]` 0.54 s → 0.04 s (Go: 0.04 s), energy of an
`array[Point]` 0.17 s → 0.02 s. A loop that calls a function or handles
strings stays generic.

Other options:

| Option | Effect |
|--------|--------|
| `zix -fmt prog.zix`      | reformats the source (indentation, spaces; comments kept) |
| `zix -tokens prog.zix`   | prints the token stream |
| `zix -ast prog.zix`      | prints the syntax tree |
| `zix -check prog.zix`    | stops after semantic + ownership analysis |
| `zix -version`           | zix version, and whether a newer one is published |
| `zix -update`            | installs the latest published version (SHA-256 fingerprint checked) |
| `zix -drops prog.zix`    | traces memory releases |
| `zix -bytecode prog.zix` | prints the VM bytecode |
| `zix -cpuprofile f.prof prog.zix` | CPU profile (read with `go tool pprof`) |
| `zix -dynamic -go` / `-c` / `-build` | forces the transpilers' dynamic mode |

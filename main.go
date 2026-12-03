// Commande zix : pipeline complète d'un source Zix.
//
//	source → Lexer → Parser → (AST) → Checker → Interpréteur
//
// Usage :
//
//	go run . <fichier.zix>        exécute le programme
//	go run . -tokens <fichier>    affiche le flux de tokens puis s'arrête
//	go run . -ast <fichier>       affiche l'AST puis s'arrête
//	go run . -check <fichier>     s'arrête après l'analyse sémantique
package main

import (
	"bufio"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/ctranspile"
	"hafizbkrcompiler/format"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/ownership"
	"hafizbkrcompiler/parser"
	"hafizbkrcompiler/pkg"
	"hafizbkrcompiler/token"
	"hafizbkrcompiler/transpile"
	"hafizbkrcompiler/vm"
)

// runtimeFS : les sources du runtime des programmes compilés en Go, embarquées
// dans le binaire zix pour que `zix -build` produise un exécutable autonome.
//
//go:embed go.mod ast/*.go object/*.go interp/*.go zrt/*.go sched/*.go
var runtimeFS embed.FS

// Version de zix (affichée par -version ; à donner dans un rapport de bug).
// `make dist` y ajoute le commit : -ldflags "-X main.Version=...".
var Version = "2.1.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "get" { // zix get <git-url> [nom]
		if err := pkg.Get(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "zix get: %v\n", err)
			os.Exit(1)
		}
		return
	}
	showTokens := flag.Bool("tokens", false, "print tokens and exit")
	showAST := flag.Bool("ast", false, "print the AST and exit")
	checkOnly := flag.Bool("check", false, "stop after semantic analysis")
	showDrops := flag.Bool("drops", false, "trace drops at end of scope")
	flag.Bool("strict", true, "strict ownership (default): unique owner for every non-copy value")
	shared := flag.Bool("shared", false, "shared mode: values may be shared between variables (also: a `// zix:shared` line)")
	flag.Bool("nogc", true, "C without garbage collector (always the case now)")
	migrate := flag.Bool("migrate", false, "check a program written for the shared mode; add `// zix:shared` if it needs it")
	useVM := flag.Bool("vm", false, "run via the compiled backend (bytecode + VM)")
	showBytecode := flag.Bool("bytecode", false, "compile and print the bytecode, then exit")
	emitGo := flag.Bool("go", false, "transpile to Go source and print it, then exit")
	dynamic := flag.Bool("dynamic", false, "with -go / -c / -build: always use the dynamic mode")
	emitC := flag.Bool("c", false, "transpile to C source and print it, then exit")
	build := flag.Bool("build", false, "compile the program to a native executable (Go toolchain; with -c: a C compiler)")
	outPath := flag.String("o", "", "output file for -build (default: program name)")
	doFmt := flag.Bool("fmt", false, "reformat the source and print it, then exit")
	cpuProfile := flag.String("cpuprofile", "", "write a CPU profile to this file")
	showVersion := flag.Bool("version", false, "print the zix version (and whether a newer one is published), then exit")
	update := flag.Bool("update", false, "download and install the latest published version of zix")
	flag.Parse()
	if *showVersion {
		fmt.Printf("zix %s (%s/%s, %s)\n", Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		reportLatest()
		return
	}
	if *update {
		if err := selfUpdate(); err != nil {
			fmt.Fprintf(os.Stderr, "zix -update: %v\n", err)
			os.Exit(1)
		}
		return
	}
	// Options après le fichier (zix -build prog.zix -o prog) : prises en compte
	// quand le programme n'est pas exécuté ; sinon elles lui sont transmises
	// (cli_args). `-build` ou `-o` après le fichier valent aussi pour zix.
	if flag.NArg() > 1 {
		rest := flag.Args()
		noRun := *build || *emitC || *emitGo || *checkOnly || *doFmt || *showTokens || *showAST || *showBytecode || *migrate
		for _, a := range rest[1:] {
			if a == "-build" || a == "--build" || a == "-o" || a == "--o" {
				noRun = true
			}
		}
		if noRun {
			if err := flag.CommandLine.Parse(rest[1:]); err != nil {
				os.Exit(2)
			}
			if flag.NArg() > 0 {
				fmt.Fprintf(os.Stderr, "unexpected argument: %s (zix [options] file.zix)\n", flag.Arg(0))
				os.Exit(2)
			}
			flag.CommandLine.Parse([]string{rest[0]}) // le fichier redevient flag.Arg(0)
		}
	}

	if *cpuProfile != "" {
		f, err := os.Create(*cpuProfile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cpuprofile: %v\n", err)
			os.Exit(1)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	if flag.NArg() < 1 {
		repl() // aucun fichier : mode interactif
		return
	}

	filename := flag.Arg(0)
	src, err := os.ReadFile(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot read %s: %v\n", filename, err)
		os.Exit(1)
	}

	// -- zix -build prog.go : compile un programme Go déjà généré (par exemple
	// par le compilateur écrit en Zix) avec le runtime embarqué.
	if *build && strings.HasSuffix(filename, ".go") {
		out := *outPath
		if out == "" {
			out = strings.TrimSuffix(filepath.Base(filename), ".go")
		}
		if err := buildExecutable(string(src), out); err != nil {
			fmt.Fprintf(os.Stderr, "build: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// -- Formateur : reparse puis réaffiche à partir de l'AST --------------
	if *doFmt { // garde commentaires et syntaxe ; seuls l'indentation et les espaces changent
		names := map[string]bool{}
		collectStructNames(filename, map[string]bool{}, names)
		p := parser.New(lexer.New(string(src)))
		for n := range names {
			p.RegisterStruct(n)
		}
		p.RegisterDecls(collectDecls(filename))
		p.ParseProgram()
		if errs := p.Errors(); len(errs) > 0 {
			reportErrors("Syntax errors", errs)
			os.Exit(1)
		}
		out, err := format.Format(string(src))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Print(out)
		return
	}

	// -- Étape 1 : analyse lexicale ----------------------------------------
	if *showTokens {
		l := lexer.New(string(src))
		for {
			t := l.Next()
			fmt.Printf("%-10s %q (line %d)\n", t.Type, t.Literal, t.Pos.Line)
			if t.Type == token.EOF {
				break
			}
		}
		return
	}

	// -- Étape 2 : analyse syntaxique (+ résolution des imports) -----------
	structNames := map[string]bool{}
	collectStructNames(filename, map[string]bool{}, structNames)
	stmts, errs := loadFile(filename, map[string]bool{}, structNames)
	if len(errs) > 0 {
		reportErrors("Syntax errors", errs)
		os.Exit(1)
	}
	program := &ast.Program{Statements: stmts}

	if *showAST {
		fmt.Print(program.String())
		return
	}

	// -- Étape 3 : analyse sémantique (types) ------------------------------
	c := checker.New()
	if !c.Check(program) {
		reportErrors("Semantic errors", c.Errors())
		os.Exit(1)
	}

	// -- Étape 4 : analyse d'ownership (propriété / déplacements) ----------
	// Mode strict par défaut (vérifie et réécrit : déplacements, copies) ;
	// mode partagé sur demande (-shared ou une ligne `// zix:shared`).
	own := ownership.NewStrict()
	if *shared || SharedPragma(filename) {
		own = ownership.New()
	}
	if *migrate {
		os.Exit(migrateFile(filename, string(src), program, own))
	}
	if !own.Check(program) {
		reportErrors("Ownership errors", own.Errors())
		if own.Strict {
			for _, h := range strictHints(own.Errors()) {
				fmt.Fprintln(os.Stderr, h)
			}
		}
		os.Exit(1)
	}

	if *checkOnly {
		fmt.Println("OK: program is valid.")
		return
	}

	// -- Backends natifs : transpilation vers Go ou C (optionnel) ----------
	generate := transpile.Generate
	if *dynamic {
		generate = transpile.GenerateDynamic
	}
	if *build && *emitC {
		cgen := ctranspile.Generate
		if *dynamic {
			cgen = ctranspile.GenerateDynamic
		}

		src, errs := cgen(program)
		if len(errs) > 0 {
			reportErrors("C transpiler errors", errs)
			os.Exit(1)
		}
		out := *outPath
		if out == "" {
			out = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		}
		if err := buildCExecutable(src, out); err != nil {
			fmt.Fprintf(os.Stderr, "build: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *build {
		src, errs := generate(program)
		if len(errs) > 0 {
			reportErrors("Transpiler errors", errs)
			os.Exit(1)
		}
		out := *outPath
		if out == "" {
			out = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		}
		if err := buildExecutable(src, out); err != nil {
			fmt.Fprintf(os.Stderr, "build: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *emitGo {
		src, errs := generate(program)
		if len(errs) > 0 {
			reportErrors("Transpiler errors", errs)
			os.Exit(1)
		}
		fmt.Print(src)
		return
	}
	if *emitC {
		cgen := ctranspile.Generate
		if *dynamic {
			cgen = ctranspile.GenerateDynamic
		}

		src, errs := cgen(program)
		if len(errs) > 0 {
			reportErrors("C transpiler errors", errs)
			os.Exit(1)
		}
		fmt.Print(src)
		return
	}

	// -- Backend compilé : bytecode + VM (optionnel) -----------------------
	if *showBytecode || *useVM {
		comp := compiler.New()
		if err := comp.Compile(program); err != nil {
			fmt.Fprintf(os.Stderr, "VM backend: %v\n", err)
			os.Exit(1)
		}
		bc := comp.Bytecode()

		if *showBytecode {
			fmt.Print(bc.Instructions.String())
			if len(bc.Constants) > 0 {
				fmt.Println("constants:")
				for i, k := range bc.Constants {
					fmt.Printf("  [%d] %s\n", i, k.Inspect())
				}
			}
			return
		}

		machine := vm.New(bc)
		machine.Args = flag.Args()[1:]
		machine.BeforeExit = pprof.StopCPUProfile
		interp.BeforeInput = func() { fmt.Print(machine.TakeOutput()) }
		err := machine.Run()
		fmt.Print(machine.Output())
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err) // même format que l'interpréteur
			if re, ok := err.(*vm.RuntimeError); ok {
				fmt.Fprint(os.Stderr, re.Trace)
			}
			pprof.StopCPUProfile()
			os.Exit(1)
		}
		return
	}

	// -- Étape 5 : exécution (interpréteur, backend par défaut) ------------
	machine := interp.New()
	machine.TraceDrops = *showDrops
	machine.Args = flag.Args()[1:]                                  // arguments après le nom du script
	machine.BeforeExit = pprof.StopCPUProfile                       // exit() ne doit pas perdre le profil
	interp.BeforeInput = func() { fmt.Print(machine.TakeOutput()) } // question affichée avant la lecture
	result := machine.Run(program)
	fmt.Print(machine.Output())
	if errObj, ok := result.(*object.Error); ok {
		fmt.Fprintf(os.Stderr, "%s\n%s", errObj.Message, errObj.Trace)
		pprof.StopCPUProfile()
		os.Exit(1)
	}
}

// buildExecutable compile un programme Go généré en exécutable autonome : le
// runtime embarqué est écrit à côté dans un module temporaire, puis go build.
func buildExecutable(goSrc, out string) error {
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("the Go toolchain is required (go not found in PATH)")
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "zix-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	err = fs.WalkDir(runtimeFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := runtimeFS.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(goSrc), 0o644); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-o", absOut, ".")
	cmd.Dir = dir
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build failed: %v\n%s", err, msg)
	}
	return nil
}

// buildCExecutable compile un programme C généré (runtime inclus) avec gcc.
func buildCExecutable(cSrc, out string) error {
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "gcc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		return fmt.Errorf("a C compiler is required (%s not found in PATH)", cc)
	}
	dir, err := os.MkdirTemp("", "zix-cbuild-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "prog.c")
	if err := os.WriteFile(file, []byte(cSrc), 0o644); err != nil {
		return err
	}
	// -fwrapv : un entier qui déborde boucle (comme en Go, sans comportement
	// indéfini), sans coût mesurable.
	cmd := exec.Command(cc, "-std=gnu11", "-O2", "-fwrapv", "-w", "-o", out, file, "-lm", "-ldl")
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s failed: %v\n%s", cc, err, msg)
	}
	return nil
}

// collectStructNames scanne lexicalement un fichier (et ses imports) pour
// recenser tous les noms de structures, afin que les littéraux `Nom{…}` soient
// reconnus même quand la structure vient d'un autre fichier.
func collectStructNames(path string, scanned, names map[string]bool) {
	abs, _ := filepath.Abs(path)
	if scanned[abs] {
		return
	}
	scanned[abs] = true
	src, err := os.ReadFile(path)
	if err != nil {
		return
	}
	l := lexer.New(string(src))
	dir := filepath.Dir(path)
	var prev token.Token
	for {
		t := l.Next()
		if prev.Type == token.STRUCT && t.Type == token.IDENT {
			names[t.Literal] = true
		}
		if prev.Type == token.IMPORT && t.Type == token.STRING {
			collectStructNames(filepath.Join(dir, t.Literal), scanned, names)
		}
		if t.Type == token.EOF {
			break
		}
		prev = t
	}
}

// collectDecls : déclarations struct / enum d'un fichier et de ses imports.
func collectDecls(path string) parser.Decls {
	all := parser.Decls{Fields: map[string][]string{}, Variants: map[string][]string{}}
	var walk func(string, map[string]bool)
	walk = func(path string, seen map[string]bool) {
		abs, _ := filepath.Abs(path)
		if seen[abs] {
			return
		}
		seen[abs] = true
		src, err := os.ReadFile(path)
		if err != nil {
			return
		}
		d := parser.ScanDecls(string(src))
		for k, v := range d.Fields {
			if _, ok := all.Fields[k]; !ok {
				all.Fields[k] = v
			}
		}
		for k, v := range d.Variants {
			if _, ok := all.Variants[k]; !ok {
				all.Variants[k] = v
			}
		}
		l := lexer.New(string(src))
		var prev token.Token
		for t := l.Next(); t.Type != token.EOF; t = l.Next() {
			if prev.Type == token.IMPORT && t.Type == token.STRING {
				if ip, err := resolveImport(filepath.Dir(path), t.Literal); err == nil {
					walk(ip, seen)
				}
			}
			prev = t
		}
	}
	walk(path, map[string]bool{})
	return all
}

// resolveImport : `import "x.zix"` est relatif au fichier importateur ;
// `import "nom"` (sans .zix) désigne un paquet installé par `zix get`.
func resolveImport(dir, path string) (string, error) {
	if pkg.IsPackageImport(path) {
		return pkg.Resolve(path)
	}
	return filepath.Join(dir, path), nil
}

// loadModule charge un module importé ; avec un alias, ses noms de premier
// niveau (fonctions, variables) sont préfixés (m__nom) : `m.nom` y accède, et
// ils n'entrent jamais en collision avec ceux du programme.
func loadModule(path, alias string, seen, structNames map[string]bool, reg *parser.Registry) ([]ast.Statement, []string) {
	if alias == "" {
		return loadFileReg(path, seen, structNames, reg)
	}
	abs, _ := filepath.Abs(path)
	key := abs + " as " + alias
	if seen[key] {
		return nil, nil
	}
	seen[key] = true
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, []string{fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	p := parser.New(lexer.New(string(src)))
	for n := range structNames {
		p.RegisterStruct(n)
	}
	p.RenameModule(alias, topLevelNames(string(src)))
	p.UseRegistry(reg)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return nil, errs
	}
	var out []ast.Statement
	for _, s := range prog.Statements {
		if imp, ok := s.(*ast.ImportStatement); ok {
			ipath, err := resolveImport(filepath.Dir(path), imp.Path)
			if err != nil {
				return nil, []string{err.Error()}
			}
			if _, err := os.Stat(ipath); err != nil {
				return nil, []string{fmt.Sprintf("line %d: cannot import \"%s\": file not found", imp.Line, imp.Path)}
			}
			sub, errs := loadModule(ipath, imp.Alias, seen, structNames, reg)
			if len(errs) > 0 {
				return nil, errs
			}
			out = append(out, sub...)
		} else {
			out = append(out, s)
		}
	}
	return out, nil
}

// topLevelNames : fonctions et variables déclarées au premier niveau d'une source.
func topLevelNames(src string) map[string]bool {
	names := map[string]bool{}
	l := lexer.New(src)
	depth := 0
	var prev token.Token
	for {
		t := l.Next()
		if t.Type == token.EOF {
			return names
		}
		switch t.Type {
		case token.LBRACE:
			depth++
		case token.RBRACE:
			depth--
		case token.IDENT:
			if depth == 0 && (prev.Type == token.FUNC || prev.Type == token.VAR) {
				names[t.Literal] = true
			}
		}
		prev = t
	}
}

// loadFile parse un fichier et insère récursivement les fichiers importés
// (dédupliqués par chemin absolu), produisant la liste d'instructions combinée.
// loadFile charge le programme principal et ses imports ; implements() (les
// interfaces) est produit une fois, avec les méthodes de tous les fichiers.
func loadFile(path string, seen, structNames map[string]bool) ([]ast.Statement, []string) {
	reg := parser.NewRegistry()
	stmts, errs := loadFileReg(path, seen, structNames, reg)
	if len(errs) > 0 {
		return nil, errs
	}
	impl, errs := reg.Finish(stmts)
	if len(errs) > 0 {
		return nil, errs
	}
	return append(impl, stmts...), nil
}

func loadFileReg(path string, seen, structNames map[string]bool, reg *parser.Registry) ([]ast.Statement, []string) {
	abs, _ := filepath.Abs(path)
	if seen[abs] {
		return nil, nil // déjà importé
	}
	seen[abs] = true

	src, err := os.ReadFile(path)
	if err != nil {
		return nil, []string{fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	p := parser.New(lexer.New(string(src)))
	for n := range structNames {
		p.RegisterStruct(n)
	}
	p.RegisterDecls(collectDecls(path)) // enums et structs des fichiers importés
	p.UseRegistry(reg)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return nil, errs
	}

	dir := filepath.Dir(path)
	var out []ast.Statement
	for _, s := range prog.Statements {
		if imp, ok := s.(*ast.ImportStatement); ok {
			ipath, err := resolveImport(dir, imp.Path)
			if err != nil {
				return nil, []string{err.Error()}
			}
			if _, err := os.Stat(ipath); err != nil {
				return nil, []string{fmt.Sprintf("line %d: cannot import \"%s\": file not found", imp.Line, imp.Path)}
			}
			sub, errs := loadModule(ipath, imp.Alias, seen, structNames, reg)
			if len(errs) > 0 {
				return nil, errs
			}
			out = append(out, sub...)
		} else {
			out = append(out, s)
		}
	}
	return out, nil
}

// repl lance une session interactive (lecture-évaluation-affichage).
func repl() {
	fmt.Println("Zix REPL — type statements; Ctrl-D to quit.")
	machine := interp.New()
	env := object.NewEnvironment()
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("zix> ")
		line, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println()
			return // fin d'entrée (Ctrl-D)
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		p := parser.New(lexer.New(line))
		prog := p.ParseProgram()
		if errs := p.Errors(); len(errs) > 0 {
			for _, e := range errs {
				fmt.Fprintln(os.Stderr, "  "+e)
			}
			continue
		}
		result := machine.EvalLine(prog, env)
		fmt.Print(machine.TakeOutput())
		switch r := result.(type) {
		case *object.Error:
			fmt.Fprintln(os.Stderr, "  "+r.Message)
		case *object.Null, nil:
			// rien à afficher
		default:
			fmt.Println(result.Inspect())
		}
	}
}

func reportErrors(title string, errs []string) {
	fmt.Fprintf(os.Stderr, "%s:\n", title)
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "  - %s\n", e)
	}
}

// SharedPragma : le fichier demande le mode partagé par une ligne
// `// zix:shared` (programmes écrits avant le mode strict, comme zix.zix).
func SharedPragma(path string) bool {
	src, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return sharedSource(string(src))
}

func sharedSource(src string) bool {
	for _, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "// zix:shared") {
			return true
		}
	}
	return false
}

// migrateFile : un programme écrit pour le mode partagé. S'il passe le mode
// strict, rien à faire ; sinon, s'il passe le mode partagé, la ligne
// `// zix:shared` est ajoutée en tête (et les points à porter sont listés).
func migrateFile(path, src string, program *ast.Program, own *ownership.Checker) int {
	if !own.Strict {
		fmt.Println("already in shared mode (// zix:shared): nothing to do.")
		return 0
	}
	if own.Check(program) {
		fmt.Println("OK: the program is valid in strict mode, nothing to change.")
		return 0
	}
	strictErrs := own.Errors()
	// Le mode partagé est vérifié sur un programme rechargé (le strict réécrit).
	names := map[string]bool{}
	collectStructNames(path, map[string]bool{}, names)
	stmts, errs := loadFile(path, map[string]bool{}, names)
	if len(errs) > 0 {
		reportErrors("Syntax errors", errs)
		return 1
	}
	if sh := ownership.New(); !sh.Check(&ast.Program{Statements: stmts}) {
		reportErrors("Ownership errors (also in shared mode)", sh.Errors())
		return 1
	}
	lines := strings.SplitAfter(src, "\n")
	at := 0
	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		at = 1 // après le shebang
	}
	pragma := "// zix:shared — values may be shared between variables (zix -migrate)\n"
	out := strings.Join(lines[:at], "") + pragma + strings.Join(lines[at:], "")
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "cannot write %s: %v\n", path, err)
		return 1
	}
	fmt.Printf("%s: added `// zix:shared` (the program relies on sharing).\n", path)
	fmt.Println("To port it to strict mode instead, fix these points and remove the line:")
	for _, e := range strictErrs {
		fmt.Println("  - " + e)
	}
	return 0
}

// strictHints : une indication par sorte d'erreur d'ownership (mode strict),
// puis le rappel du mode partagé.
func strictHints(errs []string) []string {
	kinds := []struct{ key, hint string }{
		{"after it was moved", "hint: an array, map, struct or closure has a single owner. `var b = a`, `[a]`,\n" +
			"      `S{f: a}` or passing `a` to a function that keeps it (returns, stores or modifies it)\n" +
			"      gives it away. Keep a copy with clone(a), or lend it: declare the parameter\n" +
			"      `p ref T` and call f(ref a). A function that only reads a parameter borrows it."},
		{"moved inside a loop", "hint: the value would be given away at every iteration: use clone(x) in the loop."},
		{"non-mutable reference", "hint: to modify the caller's value, declare the parameter `ref mut` and call f(ref mut x)."},
		{"expects a reference", "hint: this parameter is declared `ref` or `ref mut`: call f(ref x) or f(ref mut x)."},
		{"expects a mutable reference", "hint: this parameter is declared `ref mut`: call f(ref mut x)."},
		{"captured by a closure", "hint: a closure that reads a variable freezes it: modify it before creating the\n" +
			"      closure, or give the closure a copy (clone(x))."},
		{"borrow cannot be stored", "hint: `ref x` is only allowed as a call argument."},
	}
	var out []string
	for _, k := range kinds {
		for _, e := range errs {
			if strings.Contains(e, k.key) {
				out = append(out, k.hint)
				break
			}
		}
	}
	return append(out, "      (former shared mode: a `// zix:shared` line at the top of the file; zix -migrate adds it)")
}

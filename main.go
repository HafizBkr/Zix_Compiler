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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/ctranspile"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/ownership"
	"hafizbkrcompiler/parser"
	"hafizbkrcompiler/token"
	"hafizbkrcompiler/transpile"
	"hafizbkrcompiler/vm"
)

func main() {
	showTokens := flag.Bool("tokens", false, "print tokens and exit")
	showAST := flag.Bool("ast", false, "print the AST and exit")
	checkOnly := flag.Bool("check", false, "stop after semantic analysis")
	showDrops := flag.Bool("drops", false, "trace drops at end of scope")
	useVM := flag.Bool("vm", false, "run via the compiled backend (bytecode + VM)")
	showBytecode := flag.Bool("bytecode", false, "compile and print the bytecode, then exit")
	emitGo := flag.Bool("go", false, "transpile to Go source and print it, then exit")
	emitC := flag.Bool("c", false, "transpile to C source and print it, then exit")
	doFmt := flag.Bool("fmt", false, "reformat the source and print it, then exit")
	cpuProfile := flag.String("cpuprofile", "", "write a CPU profile to this file")
	flag.Parse()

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

	// -- Formateur : reparse puis réaffiche à partir de l'AST --------------
	if *doFmt {
		names := map[string]bool{}
		collectStructNames(filename, map[string]bool{}, names)
		p := parser.New(lexer.New(string(src)))
		for n := range names {
			p.RegisterStruct(n)
		}
		prog := p.ParseProgram()
		if errs := p.Errors(); len(errs) > 0 {
			reportErrors("Syntax errors", errs)
			os.Exit(1)
		}
		fmt.Print(prog.String())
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
	own := ownership.New()
	if !own.Check(program) {
		reportErrors("Ownership errors", own.Errors())
		os.Exit(1)
	}

	if *checkOnly {
		fmt.Println("OK: program is valid.")
		return
	}

	// -- Backends natifs : transpilation vers Go ou C (optionnel) ----------
	if *emitGo {
		src, errs := transpile.Generate(program)
		if len(errs) > 0 {
			reportErrors("Transpiler errors", errs)
			os.Exit(1)
		}
		fmt.Print(src)
		return
	}
	if *emitC {
		src, errs := ctranspile.Generate(program)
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
		err := machine.Run()
		fmt.Print(machine.Output())
		if err != nil {
			fmt.Fprintf(os.Stderr, "VM error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// -- Étape 5 : exécution (interpréteur, backend par défaut) ------------
	machine := interp.New()
	machine.TraceDrops = *showDrops
	machine.Args = flag.Args()[1:] // arguments après le nom du script
	result := machine.Run(program)
	fmt.Print(machine.Output())
	if errObj, ok := result.(*object.Error); ok {
		fmt.Fprintf(os.Stderr, "%s\n", errObj.Message)
		pprof.StopCPUProfile()
		os.Exit(1)
	}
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

// loadFile parse un fichier et insère récursivement les fichiers importés
// (dédupliqués par chemin absolu), produisant la liste d'instructions combinée.
func loadFile(path string, seen, structNames map[string]bool) ([]ast.Statement, []string) {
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
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return nil, errs
	}

	dir := filepath.Dir(path)
	var out []ast.Statement
	for _, s := range prog.Statements {
		if imp, ok := s.(*ast.ImportStatement); ok {
			sub, errs := loadFile(filepath.Join(dir, imp.Path), seen, structNames)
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

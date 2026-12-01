package ownership

// Paramètres empruntés par défaut (mode strict).
//
// Un paramètre non `ref` que la fonction ne fait que LIRE est emprunté : à
// l'appel, la variable passée n'est ni déplacée ni copiée, et l'appelant peut
// continuer à l'utiliser. Le paramètre est « consommé » (donc possédé, comme
// avant) si la fonction le réaffecte, modifie son contenu (t[i] = v, s.f = v,
// put, méthode `ref mut`, `ref mut p`), le renvoie tel quel, le passe là où une
// valeur est prise (push, send, spawn, paramètre consommé d'une autre
// fonction, fonction inconnue) ou le capture dans une closure. Le calcul est
// un point fixe sur toutes les fonctions (appels mutuels, récursion).

import "hafizbkrcompiler/ast"

// inferBorrows marque les paramètres empruntés des fonctions données.
func (c *Checker) inferBorrows(fns []*ast.FunctionDeclaration) {
	for _, fn := range fns { // hypothèse optimiste, puis on retire
		s := c.funcs[fn.Name]
		for k := range s.params {
			s.params[k].borrow = !s.params[k].ref
		}
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range fns {
			cons := c.consumedParams(fn)
			s := c.funcs[fn.Name]
			for k, p := range fn.Parameters {
				if k < len(s.params) && s.params[k].borrow && cons[p.Name] {
					s.params[k].borrow = false
					changed = true
				}
			}
		}
	}
}

// consumedParams : paramètres (non ref) dont la fonction prend la propriété.
func (c *Checker) consumedParams(fn *ast.FunctionDeclaration) map[string]bool {
	ps := map[string]bool{}
	for _, p := range fn.Parameters {
		if !p.Ref {
			ps[p.Name] = true
		}
	}
	cons := map[string]bool{}
	param := func(e ast.Expression) (string, bool) {
		id, ok := e.(*ast.Identifier)
		if ok && ps[id.Name] {
			return id.Name, true
		}
		return "", false
	}
	root := func(e ast.Expression) {
		if r := rootVar(e); r != nil && ps[r.Name] {
			cons[r.Name] = true
		}
	}
	// Tout paramètre mentionné dans une closure (ou fonction imbriquée) est
	// considéré comme capturé.
	var capE func(ast.Expression)
	var capS func([]ast.Statement)
	capE = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			if ps[n.Name] {
				cons[n.Name] = true
			}
		case *ast.BorrowExpression:
			if ps[n.Name] {
				cons[n.Name] = true
			}
		case *ast.InfixExpression:
			capE(n.Left)
			capE(n.Right)
		case *ast.PrefixExpression:
			capE(n.Right)
		case *ast.IndexExpression:
			capE(n.Left)
			capE(n.Index)
		case *ast.FieldAccess:
			capE(n.Target)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				capE(a)
			}
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				capE(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				capE(f.Value)
			}
		case *ast.FunctionLiteral:
			capS(n.Body.Statements)
		}
	}
	capS = func(list []ast.Statement) {
		walkStmts(list, capE, func(name string) {
			if ps[name] {
				cons[name] = true
			}
		})
	}
	var expr func(ast.Expression)
	expr = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.CallExpression:
			builtin := c.builtins[n.Callee] || n.Callee == "implements"
			for k, a := range n.Arguments {
				name, isParam := param(a)
				if !isParam {
					if builtin && n.Callee == "put" && k == 0 {
						root(a) // put(p.m, ...) modifie le contenu de p
					}
					expr(a)
					continue
				}
				switch {
				case builtin:
					if ownedArg(n.Callee, k) || (n.Callee == "put" && k == 0) {
						cons[name] = true
					}
				case n.Method && k == 0 && c.receiverRef(n.Callee):
					if _, mut := c.receiverMode(n.Callee); mut {
						cons[name] = true
					}
				default:
					s, ok := c.funcs[n.Callee]
					if !ok || k >= len(s.params) || !s.params[k].borrow {
						cons[name] = true
					}
				}
			}
		case *ast.BorrowExpression:
			if n.Mutable && ps[n.Name] {
				cons[n.Name] = true
			}
		case *ast.InfixExpression:
			expr(n.Left)
			expr(n.Right)
		case *ast.PrefixExpression:
			expr(n.Right)
		case *ast.IndexExpression:
			expr(n.Left)
			expr(n.Index)
		case *ast.FieldAccess:
			expr(n.Target)
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				expr(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				expr(f.Value)
			}
		case *ast.FunctionLiteral:
			capS(n.Body.Statements)
		}
	}
	var stmts func([]ast.Statement)
	stmts = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				expr(n.Value)
				if ps[n.Name] {
					cons[n.Name] = true // masqué : on reste prudent
				}
			case *ast.AssignStatement:
				if ps[n.Name] {
					cons[n.Name] = true
				}
				expr(n.Value)
			case *ast.FieldAssignStatement:
				root(n.Target)
				expr(n.Target)
				expr(n.Value)
			case *ast.IndexAssignStatement:
				root(n.Target)
				expr(n.Target)
				expr(n.Index)
				expr(n.Value)
			case *ast.ReturnStatement:
				if n.Value != nil {
					if name, ok := param(n.Value); ok {
						cons[name] = true
					} else {
						expr(n.Value)
					}
				}
			case *ast.ExpressionStatement:
				expr(n.Expression)
			case *ast.IfStatement:
				expr(n.Condition)
				stmts(n.Consequence.Statements)
				if n.Alternative != nil {
					stmts(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				expr(n.Condition)
				stmts(n.Body.Statements)
			case *ast.ForStatement:
				expr(n.Iterable)
				if ps[n.Var] {
					cons[n.Var] = true
				}
				stmts(n.Body.Statements)
			case *ast.TryStatement:
				stmts(n.Body.Statements)
				if ps[n.ErrVar] {
					cons[n.ErrVar] = true
				}
				stmts(n.Handler.Statements)
			case *ast.SwitchStatement:
				expr(n.Subject)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						expr(v)
					}
					stmts(cs.Body.Statements)
				}
			case *ast.FunctionDeclaration:
				capS(n.Body.Statements)
			}
		}
	}
	stmts(fn.Body.Statements)
	return cons
}

// receiverRef : la méthode prend son récepteur par ref (auto-emprunt).
func (c *Checker) receiverRef(name string) bool {
	ref, _ := c.receiverMode(name)
	return ref
}

// walkStmts applique e à chaque expression d'une suite d'instructions et
// decl à chaque nom affecté ou déclaré.
func walkStmts(list []ast.Statement, e func(ast.Expression), decl func(string)) {
	for _, s := range list {
		switch n := s.(type) {
		case *ast.VariableDeclaration:
			e(n.Value)
			decl(n.Name)
		case *ast.AssignStatement:
			decl(n.Name)
			e(n.Value)
		case *ast.FieldAssignStatement:
			e(n.Target)
			e(n.Value)
		case *ast.IndexAssignStatement:
			e(n.Target)
			e(n.Index)
			e(n.Value)
		case *ast.ReturnStatement:
			if n.Value != nil {
				e(n.Value)
			}
		case *ast.ExpressionStatement:
			e(n.Expression)
		case *ast.IfStatement:
			e(n.Condition)
			walkStmts(n.Consequence.Statements, e, decl)
			if n.Alternative != nil {
				walkStmts(n.Alternative.Statements, e, decl)
			}
		case *ast.WhileStatement:
			e(n.Condition)
			walkStmts(n.Body.Statements, e, decl)
		case *ast.ForStatement:
			e(n.Iterable)
			walkStmts(n.Body.Statements, e, decl)
		case *ast.TryStatement:
			walkStmts(n.Body.Statements, e, decl)
			walkStmts(n.Handler.Statements, e, decl)
		case *ast.SwitchStatement:
			e(n.Subject)
			for _, cs := range n.Cases {
				for _, v := range cs.Values {
					e(v)
				}
				walkStmts(cs.Body.Statements, e, decl)
			}
		case *ast.FunctionDeclaration:
			walkStmts(n.Body.Statements, e, decl)
		}
	}
}

// capturedNames ajoute à acc les noms utilisés (lus, empruntés, affectés)
// dans list, fonctions imbriquées comprises (comme cap_stmts dans check.zix).
func capturedNames(list []ast.Statement, acc map[string]bool) {
	var e func(ast.Expression)
	e = func(x ast.Expression) {
		switch n := x.(type) {
		case *ast.Identifier:
			acc[n.Name] = true
		case *ast.BorrowExpression:
			acc[n.Name] = true
		case *ast.InfixExpression:
			e(n.Left)
			e(n.Right)
		case *ast.PrefixExpression:
			e(n.Right)
		case *ast.IndexExpression:
			e(n.Left)
			e(n.Index)
		case *ast.FieldAccess:
			e(n.Target)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				e(a)
			}
		case *ast.ArrayLiteral:
			for _, y := range n.Elements {
				e(y)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				e(f.Value)
			}
		case *ast.FunctionLiteral:
			capturedNames(n.Body.Statements, acc)
		}
	}
	walkStmts(list, e, func(name string) { acc[name] = true })
}

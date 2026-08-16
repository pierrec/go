// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package enumswitch defines an Analyzer that checks for non-exhaustive
// switches over iota-defined enum types.
package enumswitch

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const Doc = `check switches on iota-defined enum types for missing cases

An enum type is a defined integer type with a single const (...)
declaration whose constants are defined using iota. When enabled
with -enumswitch.check=true, the analyzer reports switch statements
over enum values that neither cover every one of the enum's
constants nor have a default case.

This check is opt-in because non-exhaustive switches are a common
(and legitimate) Go idiom.`

var Analyzer = &analysis.Analyzer{
	Name:      "enumswitch",
	Doc:       Doc,
	Requires:  []*analysis.Analyzer{inspect.Analyzer},
	FactTypes: []analysis.Fact{new(enumFact)},
	Run:       run,
}

// check is set by the -check flag and gates the analysis: the
// analyzer is registered in the vet suite, but is silent unless
// explicitly enabled.
var check bool

func init() {
	Analyzer.Flags.BoolVar(&check, "check", false, "report non-exhaustive switches over iota-defined enum types")
}

// enumValue records one of an enum's constants.
type enumValue struct {
	name string
	val  constant.Value
}

// enumFact is the fact exported for enum types, so that switches over
// enum values in other packages can be checked as well.
type enumFact struct {
	Values []enumFactValue
}

func (*enumFact) AFact() {}

type enumFactValue struct {
	Name  string
	Value string // exact string form of the constant's value
}

func valuesToFact(values []enumValue) []enumFactValue {
	fact := make([]enumFactValue, len(values))
	for i, v := range values {
		fact[i] = enumFactValue{Name: v.name, Value: v.val.ExactString()}
	}
	return fact
}

func valuesFromFact(fact enumFact) []enumValue {
	values := make([]enumValue, len(fact.Values))
	for i, v := range fact.Values {
		values[i] = enumValue{name: v.Name, val: constant.MakeFromLiteral(v.Value, token.INT, 0)}
	}
	return values
}

func run(pass *analysis.Pass) (any, error) {
	if !check {
		return nil, nil
	}

	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	enums := make(map[*types.TypeName][]enumValue)

	// First, collect the enum definitions from const declarations.
	inspect.Preorder([]ast.Node{(*ast.GenDecl)(nil)}, func(n ast.Node) {
		decl := n.(*ast.GenDecl)
		if decl.Tok != token.CONST || decl.Lparen == token.NoPos || len(decl.Specs) == 0 {
			return
		}
		first, ok := decl.Specs[0].(*ast.ValueSpec)
		if !ok || len(first.Names) != 1 || len(first.Values) != 1 || !usesIota(first.Values[0]) {
			return
		}
		c, ok := pass.TypesInfo.Defs[first.Names[0]].(*types.Const)
		if !ok {
			return
		}
		typ, ok := c.Type().(*types.Named)
		if !ok {
			return
		}
		if b, ok := typ.Underlying().(*types.Basic); !ok || b.Info()&types.IsInteger == 0 {
			return
		}
		if _, exists := enums[typ.Obj()]; exists {
			return // keep the first declaration
		}

		values := make([]enumValue, 0, len(decl.Specs))
		for _, spec := range decl.Specs {
			spec, ok := spec.(*ast.ValueSpec)
			if !ok || len(spec.Names) != 1 {
				return // not a simple enum declaration
			}
			if spec.Names[0].Name == "_" {
				continue // skipped value; it cannot be named in a switch
			}
			c, ok := pass.TypesInfo.Defs[spec.Names[0]].(*types.Const)
			if !ok || !types.Identical(c.Type(), typ) {
				return // mixed types; not a simple enum declaration
			}
			values = append(values, enumValue{name: c.Name(), val: c.Val()})
		}

		enums[typ.Obj()] = values
		pass.ExportObjectFact(typ.Obj(), &enumFact{Values: valuesToFact(values)})
	})

	// Then, check the switch statements.
	inspect.Preorder([]ast.Node{(*ast.SwitchStmt)(nil)}, func(n ast.Node) {
		sw := n.(*ast.SwitchStmt)
		if sw.Tag == nil {
			return
		}
		t := pass.TypesInfo.TypeOf(sw.Tag)
		typ, ok := t.(*types.Named)
		if !ok {
			return
		}

		values, ok := enums[typ.Obj()]
		if !ok {
			// The enum may be defined in another package.
			var fact enumFact
			if !pass.ImportObjectFact(typ.Obj(), &fact) {
				return
			}
			values = valuesFromFact(fact)
		}

		covered := make(map[string]bool)
		for _, stmt := range sw.Body.List {
			clause, ok := stmt.(*ast.CaseClause)
			if !ok {
				return // malformed switch
			}
			if len(clause.List) == 0 {
				return // a default case covers all values
			}
			for _, expr := range clause.List {
				tv, ok := pass.TypesInfo.Types[expr]
				if !ok || tv.Value == nil {
					return // cannot determine the case's value
				}
				covered[tv.Value.ExactString()] = true
			}
		}

		var missing []string
		for _, v := range values {
			if !covered[v.val.ExactString()] {
				missing = append(missing, v.name)
			}
		}
		if len(missing) == 0 {
			return
		}
		pass.Reportf(sw.Tag.Pos(), "missing cases in switch on %s: %s", types.TypeString(typ, types.RelativeTo(pass.Pkg)), strings.Join(missing, ", "))
	})

	return nil, nil
}

// usesIota reports whether the expression (which must be a constant
// expression) refers to the predeclared iota identifier.
func usesIota(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
			found = true
			return false
		}
		return true
	})
	return found
}

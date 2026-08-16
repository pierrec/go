// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/ir"
	"cmd/compile/internal/typecheck"
	"cmd/compile/internal/types"
	"cmd/internal/src"
)

// tryExprStmts desugars the call operand of a "?" expression. It returns:
//
//   - as: the statement assigning the call's results (including its error
//     result) to fresh temporaries,
//   - guard: an if-statement propagating a non-nil error to the caller,
//   - vals: the temporaries holding the call's non-error results,
//   - errv: the temporary holding the call's error result.
//
// For example, for f() returning (T1, T2, error) in a function returning
// (R1, R2, error), it produces (schematically):
//
//	t1, t2, err := f()
//	if err != nil {
//		z1 := zero(R1)
//		z2 := zero(R2)
//		return z1, z2, err
//	}
//
// with vals == [t1, t2] and errv == err.
func (r *reader) tryExprStmts(pos src.XPos, call ir.Node) (as ir.Node, guard *ir.IfStmt, vals []ir.Node, errv *ir.Name) {
	// Collect the call's result types.
	var resultTypes []*types.Type
	if t := call.Type(); t.IsFuncArgStruct() {
		fs := t.Fields()
		resultTypes = make([]*types.Type, len(fs))
		for i, f := range fs {
			resultTypes[i] = f.Type
		}
	} else {
		resultTypes = []*types.Type{t}
	}
	n := len(resultTypes)

	// Assign the call's results to fresh temporaries.
	temps := make([]*ir.Name, n)
	for i, typ := range resultTypes {
		temps[i] = r.temp(pos, typ)
	}

	if n == 1 {
		a := ir.NewAssignStmt(pos, temps[0], call)
		a.Def = true
		a.PtrInit().Append(ir.NewDecl(pos, ir.ODCL, temps[0]))
		temps[0].Defn = a
		as = a
	} else {
		a := ir.NewAssignListStmt(pos, ir.OAS2, nil, []ir.Node{call})
		a.Def = true
		for i := range temps {
			temps[i].Defn = a
			a.PtrInit().Append(ir.NewDecl(pos, ir.ODCL, temps[i]))
			a.Lhs.Append(temps[i])
		}
		as = a
	}

	// if err != zero { z1 := zero(R1); ...; return z1, ..., zm, err }
	errv = temps[n-1]
	var inits ir.Nodes
	cond := ir.NewBinaryExpr(pos, ir.ONE, errv, r.zeroValue(pos, errv.Type(), &inits))

	var body ir.Nodes
	body = append(body, inits...)
	var results []ir.Node
	if rt := r.curfn.Type().Results(); rt != nil {
		for i := 0; i+1 < len(rt); i++ {
			z := r.zeroValue(pos, rt[i].Type, &body)
			results = append(results, z)
		}
	}
	results = append(results, errv)
	body = append(body, ir.NewReturnStmt(pos, results))
	guard = ir.NewIfStmt(pos, cond, []ir.Node(body), nil)

	vals = make([]ir.Node, n-1)
	for i := range vals {
		vals[i] = temps[i]
	}
	return as, guard, vals, errv
}

// zeroValue returns an expression representing the zero value of typ.
// If initialization statements are needed to construct it, they are
// appended to init (which must be evaluated before the expression).
func (r *reader) zeroValue(pos src.XPos, typ *types.Type, init *ir.Nodes) ir.Node {
	switch {
	case typ.HasNil(), typ.IsInteger(), typ.IsFloat(), typ.IsComplex(),
		typ.IsBoolean(), typ.IsString(), typ.IsArray(), typ.IsStruct():
		return ir.NewZero(pos, typ)
	}
	tmp := r.temp(pos, typ)
	as := ir.NewAssignStmt(pos, tmp, nil) // zero-initializes tmp
	as.PtrInit().Append(ir.NewDecl(pos, ir.ODCL, tmp))
	init.Append(typecheck.Stmt(as))
	return tmp
}

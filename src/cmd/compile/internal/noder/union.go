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

// unionField desugars a union member access x.f into a run-time tag
// check followed by the field read:
//
//	if x.$union.tag != i {
//		panic("union: value does not match the active member")
//	}
//	x.f
func (r *reader) unionField(pos src.XPos, x ir.Node, idx int64) ir.Node {
	t := x.Type()
	if t.IsPtr() {
		t = t.Elem()
	}

	// Evaluate x only once.
	var init ir.Nodes
	tmp := r.tempCopy(pos, x, &init)

	member := t.Field(int(idx) + 1) // skip the hidden tag field

	cond := ir.NewBinaryExpr(pos, ir.ONE, tagAccess(pos, t, tmp), ir.NewInt(pos, idx))
	pan := typecheck.Expr(ir.NewUnaryExpr(pos, ir.OPANIC, ir.NewString(pos, "union: value does not match the active member")))
	guard := ir.NewIfStmt(pos, cond, []ir.Node{pan}, nil)

	dot := ir.NewSelectorExpr(pos, ir.ODOT, tmp, member.Sym)
	dot.Selection = member
	dot.SetType(member.Type)
	dot = typecheck.Expr(dot).(*ir.SelectorExpr)

	init.Append(typecheck.Stmt(guard))
	return typecheck.Expr(ir.InitExpr([]ir.Node(init), dot))
}

// tagAccess returns an expression that reads the hidden tag of the
// union value x.
func tagAccess(pos src.XPos, t *types.Type, x ir.Node) ir.Node {
	tag := t.TagField()
	dot := ir.NewSelectorExpr(pos, ir.ODOT, x, tag.Sym)
	dot.Selection = tag
	dot.SetType(tag.Type)
	return typecheck.Expr(dot)
}

// unionMember reads member idx of union value x without a tag check;
// the caller guarantees that the member is active.
func (r *reader) unionMember(pos src.XPos, x ir.Node, idx int64) ir.Node {
	t := x.Type()
	if t.IsPtr() {
		t = t.Elem()
	}
	member := t.Field(int(idx) + 1) // skip the hidden tag field
	dot := ir.NewSelectorExpr(pos, ir.ODOT, x, member.Sym)
	dot.Selection = member
	dot.SetType(member.Type)
	return typecheck.Expr(dot).(*ir.SelectorExpr)
}

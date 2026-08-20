// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"go/ast"
	. "internal/types/errors"
)

// A Sum represents a union (sum) type: a value whose fields all share
// the same storage, exactly one of which is active at any given time.
// The types of the fields must be distinct, and there must be at
// least two.
type Sum struct {
	fields []*Var // fields != nil indicates the sum is set up
}

// NewSum returns a new union type with the given fields.
// The field types must be distinct.
func NewSum(fields []*Var) *Sum {
	s := &Sum{fields: fields}
	s.markComplete()
	return s
}

// Len returns the number of union members.
func (s *Sum) Len() int { return len(s.fields) }

// At returns the i'th union member for 0 <= i < Len().
func (s *Sum) At(i int) *Var { return s.fields[i] }

func (s *Sum) Underlying() Type { return s }
func (s *Sum) String() string   { return TypeString(s, nil) }

func (s *Sum) markComplete() {
	if s.fields == nil {
		s.fields = make([]*Var, 0)
	}
}

func (check *Checker) sumType(sutyp *Sum, e *ast.UnionType) {
	if e.Fields == nil {
		sutyp.markComplete()
		return
	}

	var fields []*Var

	// for double-declaration checks
	var fset objset

	var typ Type
	add := func(ident *ast.Ident, embedded bool) {
		pos := ident.Pos()
		name := ident.Name
		fld := NewField(pos, check.pkg, name, typ, embedded)
		// spec: "Within a union, non-blank field names must be unique."
		if name == "_" || check.declareInSet(&fset, pos, fld) {
			fields = append(fields, fld)
			check.recordDef(ident, fld)
		}
	}

	var prev ast.Expr
	for i, f := range e.Fields.List {
		// Fields declared syntactically with the same type (e.g.: a, b, c T)
		// share the same type expression. Only check type if it's a new type.
		if i == 0 || f.Type != prev {
			typ = check.varType(f.Type)
			prev = f.Type
		}
		if len(f.Names) > 0 {
			// named field
			for _, name := range f.Names {
				add(name, false)
			}
		} else {
			// embedded field
			pos := f.Type.Pos() // position of type, for errors
			name := embeddedFieldIdent(f.Type)
			if name == nil {
				check.errorf(atPos(pos), InvalidSyntaxTree, "invalid embedded field type %s", f.Type)
				name = ast.NewIdent("_")
				name.NamePos = pos
			}
			add(name, true)
		}
	}

	// spec: "The types of a union's fields must be distinct."
	for i := range fields {
		for j := 0; j < i; j++ {
			if Identical(fields[i].typ, fields[j].typ) {
				check.errorf(fields[i], InvalidUnionType, "duplicate type %s in union", fields[i].typ)
			}
		}
	}

	// spec: "A union must have at least two fields."
	if len(fields) < 2 {
		check.error(e, InvalidUnionType, "union must have at least 2 members")
	}

	sutyp.fields = fields
}

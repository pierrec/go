// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains tests for the enumswitch checker.

package enumswitch

type Color int

const (
	Red Color = iota
	Green
	Blue
)

// Not an enum: the constants don't use iota.
type Kind int

const (
	KindA Kind = 1
	KindB Kind = 2
)

// Not an enum: the type's underlying type is not an integer.
type Flag bool

const (
	FlagOff Flag = false
	FlagOn  Flag = true
)

// Not an enum: a single-line declaration.
const Single Color = iota

func _() {
	var c Color
	switch c { // ERROR "missing cases in switch on Color: Green, Blue"
	case Red:
	}

	switch c { // ok
	case Red, Green:
	case Blue:
	}

	switch c { // ok
	default:
	}

	switch c { // ok
	case 0, 1, 2:
	}

	switch c { // ok: non-constant cases are not checked
	case c:
	}

	switch { // ok: no tag
	case c == Red:
	}

	// Not an enum type: no diagnostic.
	var k Kind
	switch k {
	case KindA:
	}

	var f Flag
	switch f { // Flag's const block is an iota list, but its underlying type is not an integer: no diagnostic
	case FlagOff:
	}
}

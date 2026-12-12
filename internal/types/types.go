package types

import (
	"fmt"
	"iter"
	"strings"

	"github.com/chenota/acc/internal/buildcfg"
	"github.com/chenota/acc/internal/target"
)

type Kind int

const (
	KUnknown Kind = iota // important that unknown is the zero value
	KUnit
	KUntypedInt
	KInt
	KFunction
	KPointer
	KTuple
	KUntypedNil
	KInt64
	KBool
	KFlags
	KInt8
	KInt16
	KUint8
	KUint16
	KUint32
	KUint64
	KInt32
	KUint
)

var (
	IntSize     = 8
	PointerSize = 8
)

func ResolveWidths() error {
	tgt, err := target.For(buildcfg.TargetArch(), buildcfg.TargetOS())
	if err != nil {
		return err
	}

	IntSize = tgt.IntSize
	PointerSize = tgt.PointerSize
	return nil
}

// code pointer, environment pointer
var funcLayout = Tuple([]*Type{UnitPointer(), UnitPointer()})

type Type struct {
	kind Kind // making this private so outside callers are forced to use Equal.

	// for KFunction and KTuple
	params []*Type
	result *Type
}

func Equal(a *Type, b *Type) bool {
	if a == nil || b == nil {
		return false
	}

	// function comparison
	if a.kind == KFunction && b.kind == KFunction {
		if !Equal(a.result, b.result) {
			return false
		}
		if len(a.params) != len(b.params) {
			return false
		}
		for i := range a.params {
			if !Equal(a.params[i], b.params[i]) {
				return false
			}
		}
		return true
	}

	// tuple comparison
	if a.kind == KTuple && b.kind == KTuple {
		if len(a.params) != len(b.params) {
			return false
		}
		for i := range a.params {
			if !Equal(a.params[i], b.params[i]) {
				return false
			}
		}
		return true
	}

	// pointer comparison
	if a.kind == KPointer && b.kind == KPointer {
		return Equal(a.result, b.result)
	}

	// atom comparison: just use the kinds
	return a.kind == b.kind
}

func (t *Type) IsConcreteNumeric() bool {
	if t == nil {
		return false
	}

	switch t.kind {
	case KInt, KInt8, KInt16, KInt32, KInt64, KUint, KUint8, KUint16, KUint32, KUint64:
		return true
	default:
		return false
	}
}

func (t *Type) IsUnsigned() bool {
	if t == nil {
		return false
	}

	switch t.kind {
	case KUint, KUint8, KUint16, KUint32, KUint64:
		return true
	default:
		return false
	}
}

func (t *Type) String() string {
	switch t.kind {
	case KUnit:
		return "()"
	case KUntypedInt:
		return "untyped int"
	case KUntypedNil:
		return "untyped nil"
	case KInt:
		return "int"
	case KInt8:
		return "int8"
	case KInt16:
		return "int16"
	case KInt32:
		return "int32"
	case KInt64:
		return "int64"
	case KUint:
		return "uint"
	case KUint8:
		return "uint8"
	case KUint16:
		return "uint16"
	case KUint32:
		return "uint32"
	case KUint64:
		return "uint64"
	case KBool:
		return "bool"
	case KFlags:
		return "flags"
	case KFunction:
		params := make([]string, len(t.params))
		for i := range t.params {
			params[i] = t.params[i].String()
		}

		return fmt.Sprintf("fun (%s) -> %v", strings.Join(params, ","), t.result)
	case KTuple:
		elems := make([]string, len(t.params))
		for i := range t.params {
			elems[i] = t.params[i].String()
		}

		// a single element needs the trailing comma to read back as a tuple
		if len(elems) == 1 {
			return fmt.Sprintf("(%s,)", elems[0])
		}

		return fmt.Sprintf("(%s)", strings.Join(elems, ", "))
	case KPointer:
		return fmt.Sprintf("*%v", t.result)
	default:
		return "unknown"
	}
}

func (t *Type) IsUntypedNumeric() bool {
	if t == nil {
		return false
	}

	return t.kind == KUntypedInt
}

// IsUntypedNil reports whether t is the type of an unresolved nil literal.
func (t *Type) IsUntypedNil() bool {
	if t == nil {
		return false
	}

	return t.kind == KUntypedNil
}

func (t *Type) IsFunction() bool {
	if t == nil {
		return false
	}

	return t.kind == KFunction
}

func (t *Type) IsTuple() bool {
	if t == nil {
		return false
	}

	return t.kind == KTuple
}

// IsAggregate reports whether t is an aggregate type
func (t *Type) IsAggregate() bool {
	return t.IsTuple() || t.IsFunction()
}

func (t *Type) IsPointer() bool {
	if t == nil {
		return false
	}

	return t.kind == KPointer
}

func (t *Type) IsBool() bool {
	if t == nil {
		return false
	}

	return t.kind == KBool
}

func (t *Type) Params() []*Type {
	if t == nil {
		return nil
	}

	return t.params
}

func (t *Type) Result() *Type {
	if t == nil {
		return nil
	}

	return t.result
}

// Offset returns the byte offset of field i within a tuple.
func (t *Type) Offset(i int) int {
	var offset int
	for _, elem := range t.params[:i] {
		offset = roundUp(offset, elem.Align()) + elem.Size()
	}

	return roundUp(offset, t.params[i].Align())
}

func (t *Type) IsFlags() bool {
	if t == nil {
		return false
	}

	return t.kind == KFlags
}

func (t *Type) IsUnit() bool {
	if t == nil {
		return false
	}

	return t.kind == KUnit
}

// IsSingleton reports whether t is a singleton type
func (t *Type) IsSingleton() bool {
	if t == nil {
		return false
	}

	switch t.kind {
	case KUnit:
		return true
	case KTuple:
		// a tuple with all singletons is a singleton itself
		for _, elem := range t.params {
			if !elem.IsSingleton() {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func Int() *Type {
	return &Type{kind: KInt}
}

func Int8() *Type {
	return &Type{kind: KInt8}
}

func Int16() *Type {
	return &Type{kind: KInt16}
}

func Int32() *Type {
	return &Type{kind: KInt32}
}

func Int64() *Type {
	return &Type{kind: KInt64}
}

func Uint() *Type {
	return &Type{kind: KUint}
}

func Uint8() *Type {
	return &Type{kind: KUint8}
}

func Uint16() *Type {
	return &Type{kind: KUint16}
}

func Uint32() *Type {
	return &Type{kind: KUint32}
}

func Uint64() *Type {
	return &Type{kind: KUint64}
}

func Bool() *Type {
	return &Type{kind: KBool}
}

func UntypedInt() *Type {
	return &Type{kind: KUntypedInt}
}

func UntypedNil() *Type {
	return &Type{kind: KUntypedNil}
}

func Function(params []*Type, result *Type) *Type {
	return &Type{
		kind:   KFunction,
		params: params,
		result: result,
	}
}

func Flags() *Type {
	return &Type{kind: KFlags}
}

func Unit() *Type {
	return &Type{kind: KUnit}
}

func Tuple(elems []*Type) *Type {
	return &Type{
		kind:   KTuple,
		params: elems,
	}
}

func Pointer(sub *Type) *Type {
	return &Type{
		kind:   KPointer,
		result: sub,
	}
}

func UnitPointer() *Type {
	return Pointer(Unit())
}

// Size returns the type's size in bytes
func (t *Type) Size() int {
	switch t.kind {
	case KUnit, KFlags:
		return 0
	case KBool, KInt8, KUint8:
		return 1
	case KInt16, KUint16:
		return 2
	case KInt32, KUint32:
		return 4
	case KInt64, KUint64:
		return 8
	case KInt, KUint:
		return IntSize
	case KPointer:
		return PointerSize
	case KTuple:
		var size int
		for _, elem := range t.params {
			size = roundUp(size, elem.Align()) + elem.Size()
		}
		return roundUp(size, t.Align())
	case KFunction:
		return funcLayout.Size()
	default:
		return 8
	}
}

// Align returns the address alignment the type requires, in bytes.
func (t *Type) Align() int {
	switch t.kind {
	case KUnit, KBool, KFlags, KInt8, KUint8:
		return 1
	case KInt16, KUint16:
		return 2
	case KInt32, KUint32:
		return 4
	case KInt64, KUint64:
		return 8
	case KInt, KUint:
		return IntSize
	case KPointer:
		return PointerSize
	case KTuple:
		align := 1
		for _, elem := range t.params {
			align = max(align, elem.Align())
		}
		return align
	case KFunction:
		return funcLayout.Align()
	default:
		return 8
	}
}

// roundUp rounds x up to the next multiple of align
func roundUp(x, align int) int {
	return (x + align - 1) &^ (align - 1)
}

// Leaves yields the atomic components of t
func (t *Type) Leaves() iter.Seq2[int, *Type] {
	return func(yield func(int, *Type) bool) {
		t.leaves(0, yield)
	}
}

func (t *Type) leaves(base int, yield func(int, *Type) bool) bool {
	if t == nil {
		return false
	}

	// singletons can be skipped here since they take up no space
	if t.IsSingleton() {
		return true
	}

	switch t.kind {
	case KTuple:
		for i, elem := range t.params {
			if !elem.leaves(base+t.Offset(i), yield) {
				return false
			}
		}
		return true
	case KFunction:
		return funcLayout.leaves(base, yield)
	default:
		// everything else already fits in a register
		return yield(base, t)
	}
}

// LeafCount returns the number of leaves this type has
func (t *Type) LeafCount() int {
	var n int
	for range t.Leaves() {
		n += 1
	}
	return n
}

func (t *Type) ToDefault() *Type {
	switch {
	case Equal(t, UntypedInt()):
		return Int()
	case t.IsTuple():
		elems := make([]*Type, len(t.params))
		for i := range t.params {
			elems[i] = t.params[i].ToDefault()
		}
		return Tuple(elems)
	}
	return t
}

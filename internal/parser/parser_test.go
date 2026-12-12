package parser

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chenota/acc/internal/diagnostic"
	"github.com/chenota/acc/internal/ir"
	"github.com/chenota/acc/internal/lexer"
	"github.com/chenota/acc/internal/types"
)

func TestParser_MainFunc(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	require.NotNil(t, fun.Signature.Name)
	assert.Equal(t, "main", fun.Signature.Name.Ident())

	require.NotNil(t, fun.Signature.Result)
	assert.True(t, types.Equal(types.Int(), fun.Signature.Result.Type))

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]
	assert.Equal(t, ir.OpReturn, ret.Op)

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpInt, e.Op)
	assert.NotNil(t, e.Val.(*big.Int))
}

func TestParser_FunctionErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"missing parenthesis 1", `fun main ( -> int { return 0; }`},
		{"missing parenthesis 2", `fun main ) -> int { return 0; }`},
		{"extra parenthesis", `fun main (() -> int { return 0; }`},
		{"missing bracket 1", `fun main () -> int { return 0;`},
		{"missing bracket 2", `fun main () -> int return 0; }`},
		{"missing fun keyword", `main () -> int { return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_StmtErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"missing semicolon", `fun main () -> int { return 0 }`},
		{"let without equals", `fun main () -> int { let x 10; }`},
		{"assignment without expression", `fun main () -> int { x = ; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_ExprErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"extra int", `fun main () -> int { return 0 0; }`},
		{"missing right operand", `fun main () -> int { return 4 + ;}`},
		{"missing left operand", `fun main () -> int { return / 5; }`},
		{"operator by itself", `fun main () -> int { return *; }`},
		{"reference missing operand", `fun main () -> int { return &; }`},
		{"not missing operand", `fun main () -> int { return !; }`},
		{"or missing right operand", `fun main () -> int { return a || ; }`},
		{"and missing left operand", `fun main () -> int { return && b; }`},
		{"comparison missing right operand", `fun main () -> int { return a < ; }`},
		{"bitwise or missing right operand", `fun main () -> int { return a | ; }`},
		{"shift missing left operand", `fun main () -> int { return << 1; }`},
		{"bitwise not missing operand", `fun main () -> int { return ~; }`},
		{"malformed hex literal", `fun main () -> int { return 0xG1; }`},
		{"binary literal with non-binary digit", `fun main () -> int { return 0b12; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Precedence(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return 1 + 1 * 2; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]

	assert.Equal(t, ir.OpPlus, e.Op)

	require.Len(t, e.List, 2)
	left := e.List[0]
	right := e.List[1]

	assert.Equal(t, ir.OpInt, left.Op)
	assert.Equal(t, ir.OpTimes, right.Op)
}

func TestParser_Associativity(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return 3 - 1 - 1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]

	assert.Equal(t, ir.OpMinus, e.Op)

	require.Len(t, e.List, 2)
	left := e.List[0]
	right := e.List[1]

	assert.Equal(t, ir.OpMinus, left.Op)
	assert.Equal(t, ir.OpInt, right.Op)
}

func TestParser_NegationPrecedence(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return -x + 2; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]

	// top level should be addition
	assert.Equal(t, ir.OpPlus, e.Op)

	require.Len(t, e.List, 2)
	left := e.List[0]
	right := e.List[1]

	assert.Equal(t, ir.OpNegate, left.Op)
	assert.Equal(t, ir.OpInt, right.Op)

	require.Len(t, left.List, 1)
	assert.Equal(t, ir.OpIdent, left.List[0].Op)
}

func TestParser_PrecedenceWithParens(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return (1 + 1) * 2; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]

	assert.Equal(t, ir.OpTimes, e.Op)

	require.Len(t, e.List, 2)
	left := e.List[0]
	right := e.List[1]

	assert.Equal(t, ir.OpPlus, left.Op)
	assert.Equal(t, ir.OpInt, right.Op)
}

func TestParser_NestedParens(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return (((((0))))); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpInt, e.Op)
}

func TestParser_Ident(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return _burger123; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpIdent, e.Op)
	assert.Equal(t, "_burger123", e.Ident())
}

func TestParser_Declaration_WithType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let x int = 10; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpDeclaration, decl.Op)

	require.Len(t, decl.List, 3)
	name := decl.List[0]
	varType := decl.List[1]
	expr := decl.List[2]
	assert.Equal(t, ir.OpIdent, name.Op)
	assert.Equal(t, "x", name.Ident())
	assert.Equal(t, ir.OpType, varType.Op)
	assert.Equal(t, ir.OpInt, expr.Op)
}

func TestParser_Declaration_WithoutType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let x = 10; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpDeclaration, decl.Op)

	require.Len(t, decl.List, 3)
	name := decl.List[0]
	varType := decl.List[1]
	expr := decl.List[2]
	assert.Equal(t, ir.OpIdent, name.Op)
	assert.Equal(t, "x", name.Ident())
	assert.Nil(t, varType)
	assert.Equal(t, ir.OpInt, expr.Op)
}

func TestParser_Assignment(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { x = 10; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpAssignment, decl.Op)

	require.Len(t, decl.List, 2)
	target := decl.List[0]
	expr := decl.List[1]
	assert.Equal(t, ir.OpIdent, target.Op)
	assert.Equal(t, "x", target.Ident())
	assert.Equal(t, ir.OpInt, expr.Op)
}

func TestParser_Assignment_NonIdentTarget(t *testing.T) {
	// the parser blindly accepts any expression as an assignment target;
	// lvalue validity is enforced later in semantic analysis
	tokens := requireTokenize(t, `fun main () -> int { x + 1 = 5; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	assign := fun.Body().List[0]
	assert.Equal(t, ir.OpAssignment, assign.Op)

	require.Len(t, assign.List, 2)
	assert.Equal(t, ir.OpPlus, assign.List[0].Op)
}

func TestParser_StmtList(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let x int = 5; x = 10; return x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	assert.Len(t, fun.Body().List, 3)
}

func TestParser_AssignmentOp(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { x += 10; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpPlusEq, decl.Op)

	require.Len(t, decl.List, 2)
	target := decl.List[0]
	expr := decl.List[1]
	assert.Equal(t, ir.OpIdent, target.Op)
	assert.Equal(t, "x", target.Ident())
	assert.Equal(t, ir.OpInt, expr.Op)
}

func TestParser_BitwiseAssignmentOps(t *testing.T) {
	tests := []struct {
		op   string
		want ir.Op
	}{
		{"&=", ir.OpBitAndEq},
		{"|=", ir.OpBitOrEq},
		{"^=", ir.OpBitXorEq},
		{"<<=", ir.OpShlEq},
		{">>=", ir.OpShrEq},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun main () -> int { x %s 10; }`, tt.op))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			stmt := fun.Body().List[0]
			assert.Equal(t, tt.want, stmt.Op)

			require.Len(t, stmt.List, 2)
			assert.Equal(t, "x", stmt.List[0].Ident())
			assert.Equal(t, ir.OpInt, stmt.List[1].Op)
		})
	}
}

func TestParser_MultiGloblFunc(t *testing.T) {
	tokens := requireTokenize(t, `fun test () -> int { return 10; } fun test2 () -> int { return 10; } fun main () -> int { return 15; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 3)
	assert.Equal(t, "test", funcs[0].Signature.Name.Ident())
	assert.Equal(t, "test2", funcs[1].Signature.Name.Ident())
	assert.Equal(t, "main", funcs[2].Signature.Name.Ident())
}

func TestParser_NoParams(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	assert.Empty(t, fun.Signature.Params)
}

func TestParser_NoReturnType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	assert.Empty(t, fun.Signature.Params)

	assert.Nil(t, fun.Signature.Result)
}

func TestParser_SingleParam(t *testing.T) {
	tokens := requireTokenize(t, `fun main (x int) -> int { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	require.Len(t, fun.Signature.Params, 1)

	param := fun.Signature.Params[0]
	assert.Equal(t, ir.OpParam, param.Op)
	assert.Equal(t, fun, param.Parent)

	require.Len(t, param.List, 2)
	assert.Equal(t, ir.OpIdent, param.List[0].Op)
	assert.Equal(t, "x", param.List[0].Ident())
	assert.Equal(t, ir.OpType, param.List[1].Op)
	assert.True(t, types.Equal(types.Int(), param.List[1].Type))
}

func TestParser_MultipleParams(t *testing.T) {
	tokens := requireTokenize(t, `fun main (x int, y int, z int) -> int { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	require.Len(t, fun.Signature.Params, 3)

	assert.Equal(t, ir.OpParam, fun.Signature.Params[0].Op)
	assert.Equal(t, "x", fun.Signature.Params[0].List[0].Ident())
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[0].List[1].Type))

	assert.Equal(t, ir.OpParam, fun.Signature.Params[1].Op)
	assert.Equal(t, "y", fun.Signature.Params[1].List[0].Ident())
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[1].List[1].Type))

	assert.Equal(t, ir.OpParam, fun.Signature.Params[2].Op)
	assert.Equal(t, "z", fun.Signature.Params[2].List[0].Ident())
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[2].List[1].Type))
}

func TestParser_ParamErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"leading comma", `fun main (, x int) -> int { return 0; }`},
		{"double comma", `fun main (x int,, y int) -> int { return 0; }`},
		{"missing comma", `fun main (x int y int) -> int { return 0; }`},
		{"missing param type", `fun main (x) -> int { return 0; }`},
		{"missing param type after comma", `fun main (x,) -> int { return 0; }`},
		{"missing param name", `fun main (int) -> int { return 0; }`},
		{"comma only", `fun main (,) -> int { return 0; }`},
		{"unclosed param list", `fun main (x int, -> int { return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Call_AsStmt(t *testing.T) {
	tokens := requireTokenize(t, `fun main () { f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	call := fun.Body().List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	// the semicolon makes it a statement rather than the body's value
	assert.Nil(t, fun.Body().Value())
}

func TestParser_ExprStmt_NonCall(t *testing.T) {
	// any expression parses as a statement; semantic analysis decides which ones are allowed
	tokens := requireTokenize(t, `fun main () { x + 1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().Stmts(), 1)
	assert.Equal(t, ir.OpPlus, fun.Body().Stmts()[0].Op)
	assert.Nil(t, fun.Body().Value())
}

func TestParser_TrailingValue(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let x = 1; x + 1 }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	body := funcs[0].Body()
	require.NotNil(t, body)
	assert.Equal(t, ir.OpBlock, body.Op)
	assert.True(t, body.Attribute(ir.AHasValue))

	require.Len(t, body.Stmts(), 1)
	assert.Equal(t, ir.OpDeclaration, body.Stmts()[0].Op)

	value := body.Value()
	require.NotNil(t, value)
	assert.Equal(t, ir.OpPlus, value.Op)
}

func TestParser_TrailingValue_Only(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { 0 }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	body := funcs[0].Body()

	assert.Empty(t, body.Stmts())
	require.NotNil(t, body.Value())
	assert.Equal(t, ir.OpInt, body.Value().Op)
}

func TestParser_TrailingValueErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"two trailing values", `fun main () -> int { 1 2 }`},
		{"value before statement", `fun main () -> int { 1 return 2; }`},
		{"call missing semicolon", `fun main () { f() g(); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Call_NoArgs(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	call := ret.List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	// list holds only the callee when there are no arguments
	require.Len(t, call.List, 1)
	assert.Equal(t, ir.OpIdent, call.List[0].Op)
	assert.Equal(t, "f", call.List[0].Ident())
}

func TestParser_Call_OneArg(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return f(1); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	call := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	require.Len(t, call.List, 2)
	assert.Equal(t, ir.OpIdent, call.List[0].Op)
	assert.Equal(t, "f", call.List[0].Ident())
	assert.Equal(t, ir.OpInt, call.List[1].Op)
}

func TestParser_Call_MultipleArgs(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return f(1, 2, 3); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	call := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	require.Len(t, call.List, 4)
	assert.Equal(t, "f", call.List[0].Ident())
	assert.Equal(t, ir.OpInt, call.List[1].Op)
	assert.Equal(t, ir.OpInt, call.List[2].Op)
	assert.Equal(t, ir.OpInt, call.List[3].Op)
}

func TestParser_Call_Chained(t *testing.T) {
	// calls are left-associative
	tokens := requireTokenize(t, `fun main () -> int { return f()(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	call := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	require.Len(t, call.List, 1)
	inner := call.List[0]
	assert.Equal(t, ir.OpCall, inner.Op)
	require.Len(t, inner.List, 1)
	assert.Equal(t, "f", inner.List[0].Ident())
}

func TestParser_Call_NegationPrecedence(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return -f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpNegate, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpCall, e.List[0].Op)
}

func TestParser_Call_BinaryPrecedence(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return a + f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpPlus, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpIdent, e.List[0].Op)
	assert.Equal(t, ir.OpCall, e.List[1].Op)
}

func TestParser_CallErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"leading comma", `fun main () -> int { return f(,1); }`},
		{"double comma", `fun main () -> int { return f(1,,2); }`},
		{"missing comma", `fun main () -> int { return f(1 2); }`},
		{"unclosed paren", `fun main () -> int { return f(1; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Reference(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return &x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpRef, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpIdent, e.List[0].Op)
	assert.Equal(t, "x", e.List[0].Ident())
}

func TestParser_Dereference(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return *p; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpDeref, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpIdent, e.List[0].Op)
	assert.Equal(t, "p", e.List[0].Ident())
}

func TestParser_Dereference_Nested(t *testing.T) {
	// prefix operators bind right, so **p is *(*p)
	tokens := requireTokenize(t, `fun main () -> int { return **p; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	outer := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpDeref, outer.Op)

	require.Len(t, outer.List, 1)
	inner := outer.List[0]
	assert.Equal(t, ir.OpDeref, inner.Op)

	require.Len(t, inner.List, 1)
	assert.Equal(t, ir.OpIdent, inner.List[0].Op)
	assert.Equal(t, "p", inner.List[0].Ident())
}

func TestParser_Dereference_MultiplyPrecedence(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return *a * *b; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpTimes, e.Op)

	require.Len(t, e.List, 2)
	left := e.List[0]
	right := e.List[1]

	assert.Equal(t, ir.OpDeref, left.Op)
	require.Len(t, left.List, 1)
	assert.Equal(t, "a", left.List[0].Ident())

	assert.Equal(t, ir.OpDeref, right.Op)
	require.Len(t, right.List, 1)
	assert.Equal(t, "b", right.List[0].Ident())
}

func TestParser_Reference_BinaryPrecedence(t *testing.T) {
	// &x + 1 parses as (&x) + 1
	tokens := requireTokenize(t, `fun main () -> int { return &x + 1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpPlus, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpRef, e.List[0].Op)
	assert.Equal(t, ir.OpInt, e.List[1].Op)
}

func TestParser_Dereference_CallPrecedence(t *testing.T) {
	// *f() parses as *(f())
	tokens := requireTokenize(t, `fun main () -> int { return *f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpDeref, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpCall, e.List[0].Op)
}

func TestParser_PointerType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p *int = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpDeclaration, decl.Op)

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	assert.Equal(t, ir.OpType, varType.Op)
	require.NotNil(t, varType.Type)
	assert.True(t, types.Equal(types.Pointer(types.Int()), varType.Type))
}

func TestParser_PointerType_Nested(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p **int = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	assert.Equal(t, ir.OpType, varType.Op)
	require.NotNil(t, varType.Type)
	assert.True(t, types.Equal(types.Pointer(types.Pointer(types.Int())), varType.Type))
}

func TestParser_PointerType_Result(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> *int { return x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	require.NotNil(t, fun.Signature.Result)
	require.NotNil(t, fun.Signature.Result.Type)
	assert.True(t, types.Equal(types.Pointer(types.Int()), fun.Signature.Result.Type))
}

func TestParser_TypeErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"pointer missing subtype", `fun main () -> int { let p * = x; }`},
		{"pointer result missing subtype", `fun main () -> * { return x; }`},
		{"function type missing parameter list", `fun () -> fun {}`},
		{"function type missing closing paren", `fun () -> fun (int -> int {}`},
		{"function type missing result", `fun () -> fun (int) -> {}`},
		{"function type missing result in declaration", `fun main () -> int { let f fun (int) -> = x; }`},
		{"function type missing fun keyword", `fun () -> (int) -> int {}`},
		{"type list leading comma", `fun () -> fun (, int) {}`},
		{"type list double comma", `fun () -> fun (int,, int) {}`},
		{"type list missing comma", `fun () -> fun (int int) {}`},
		{"unit type missing closing paren", `fun () -> ( {}`},
		{"tuple type leading comma", `fun () -> (, int) {}`},
		{"tuple type double comma", `fun () -> (int,, int) {}`},
		{"tuple type missing comma", `fun () -> (int int) {}`},
		{"tuple type comma by itself", `fun () -> (,) {}`},
		{"tuple type unclosed", `fun () -> (int, int {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_AnonymousFunc(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	assert.Nil(t, fun.Signature.Name)
}

func TestParser_FuncAsExpr(t *testing.T) {
	tokens := requireTokenize(t, `fun () { let f = fun () -> int { return 10; }; return; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 2)
	innerFun := fun.Body().List[0].List[2]

	require.NotNil(t, innerFun.Signature)
	assert.Nil(t, innerFun.Signature.Name)
	assert.Len(t, innerFun.Body().List, 1)
}

func TestParser_FunType(t *testing.T) {
	tests := []struct {
		name string
		typ  string
		want *types.Type
	}{
		{
			"single param",
			`fun (int) -> int`,
			types.Function([]*types.Type{types.Int()}, types.Int()),
		},
		{
			"implicit unit result",
			`fun ()`,
			types.Function(nil, types.Unit()),
		},
		{
			"function result",
			`fun () -> fun ()`,
			types.Function(nil, types.Function(nil, types.Unit())),
		},
		{
			"multiple params",
			`fun (int, int) -> ()`,
			types.Function([]*types.Type{types.Int(), types.Int()}, types.Unit()),
		},
		{
			"function type param",
			`fun (fun (int) -> int) -> int`,
			types.Function([]*types.Type{types.Function([]*types.Type{types.Int()}, types.Int())}, types.Int()),
		},
		{
			"pointer to function",
			`*fun ()`,
			types.Pointer(types.Function(nil, types.Unit())),
		},
		{
			"bool param and result",
			`fun (bool) -> bool`,
			types.Function([]*types.Type{types.Bool()}, types.Bool()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// each type is tested as the result type of an empty function
			tokens := requireTokenize(t, fmt.Sprintf(`fun () -> %s {}`, tt.typ))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.NotNil(t, fun.Signature)
			require.NotNil(t, fun.Signature.Result)
			assert.True(t, types.Equal(tt.want, fun.Signature.Result.Type))
		})
	}
}

func TestParser_Dot(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return x.y.z; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	dot := fun.Body().List[0].List[0]

	assert.Equal(t, ir.OpDot, dot.Op)
	require.Len(t, dot.List, 2)

	// left associativity
	assert.Equal(t, ir.OpDot, dot.List[0].Op)
	assert.Equal(t, ir.OpIdent, dot.List[1].Op)
}

func TestParser_DotInt(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return x.1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	dot := fun.Body().List[0].List[0]

	assert.Equal(t, ir.OpDot, dot.Op)
	require.Len(t, dot.List, 2)

	assert.Equal(t, ir.OpInt, dot.List[1].Op)
}

func TestParser_DotIntBases(t *testing.T) {
	tests := []struct {
		name string
		test string
		want int64
	}{
		{"underscore", `fun () { return x.1_0; }`, 10},
		{"hex", `fun () { return x.0x1f; }`, 31},
		{"binary", `fun () { return x.0b11; }`, 3},
		{"octal", `fun () { return x.0o17; }`, 15},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			dot := fun.Body().List[0].List[0]

			assert.Equal(t, ir.OpDot, dot.Op)
			require.Len(t, dot.List, 2)

			index := dot.List[1]
			assert.Equal(t, ir.OpInt, index.Op)
			require.IsType(t, &big.Int{}, index.Val)
			assert.Equal(t, tt.want, index.Val.(*big.Int).Int64())
		})
	}
}

func TestParser_DotBadInt(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return x.0xG; }`)

	_, err := ParseProgram(tokens)
	require.Error(t, err)
}

func TestParser_Unit(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return (); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]

	assert.Equal(t, ir.OpUnit, e.Op)
	assert.Empty(t, e.List)
}

func TestParser_SingleElementTuple(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return (x,); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	tuple := ret.List[0]

	assert.Equal(t, ir.OpTuple, tuple.Op)

	require.Len(t, tuple.List, 1)
	assert.Equal(t, ir.OpIdent, tuple.List[0].Op)
	assert.Equal(t, "x", tuple.List[0].Ident())
}

func TestParser_Tuple(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return (x, y, z); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	tuple := ret.List[0]

	assert.Equal(t, ir.OpTuple, tuple.Op)

	require.Len(t, tuple.List, 3)
	assert.Equal(t, ir.OpIdent, tuple.List[0].Op)
	assert.Equal(t, "x", tuple.List[0].Ident())
	assert.Equal(t, ir.OpIdent, tuple.List[1].Op)
	assert.Equal(t, "y", tuple.List[1].Ident())
	assert.Equal(t, ir.OpIdent, tuple.List[2].Op)
	assert.Equal(t, "z", tuple.List[2].Ident())
}

func TestParser_TupleErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"missing separator", `fun () { return (1 2); }`},
		{"missing separator after comma", `fun () { return (1, 2 3); }`},
		{"missing closing parenthesis", `fun () { return (1 + 2; }`},
		{"missing closing parenthesis after comma", `fun () { return (1, 2; }`},
		{"leading comma", `fun () { return (, 1); }`},
		{"consecutive commas", `fun () { return (1,, 2); }`},
		{"comma by itself", `fun () { return (,); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_CallTrailingComma(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return f(1, 2,); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	call := ret.List[0]

	assert.Equal(t, ir.OpCall, call.Op)

	require.Len(t, call.List, 3)
	assert.Equal(t, ir.OpIdent, call.List[0].Op)
	assert.Equal(t, ir.OpInt, call.List[1].Op)
	assert.Equal(t, ir.OpInt, call.List[2].Op)
}

func TestParser_ParamsTrailingComma(t *testing.T) {
	tokens := requireTokenize(t, `fun main (x int, y int,) -> int { return 0; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Signature)
	require.Len(t, fun.Signature.Params, 2)

	assert.Equal(t, ir.OpParam, fun.Signature.Params[0].Op)
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[0].List[1].Type))
	assert.Equal(t, ir.OpParam, fun.Signature.Params[1].Op)
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[1].List[1].Type))
}

func TestParser_FunctionTypeTrailingComma(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let f fun (int, int,) -> int = g; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	assert.Equal(t, ir.OpDeclaration, decl.Op)

	require.Len(t, decl.List, 3)
	declType := decl.List[1]
	require.NotNil(t, declType)
	assert.True(t, types.Equal(types.Function([]*types.Type{types.Int(), types.Int()}, types.Int()), declType.Type))
}

func TestParser_UnitType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let u () = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)
	assert.True(t, types.Equal(types.Unit(), varType.Type))
}

func TestParser_ParenthesizedType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p (int) = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)

	assert.True(t, types.Equal(types.Int(), varType.Type))
}

func TestParser_SingleElementTupleType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p (int,) = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)

	assert.True(t, types.Equal(types.Tuple([]*types.Type{types.Int()}), varType.Type))
	assert.False(t, types.Equal(types.Int(), varType.Type))
}

func TestParser_TupleType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p (int, *int, int) = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)

	expected := types.Tuple([]*types.Type{types.Int(), types.Pointer(types.Int()), types.Int()})
	assert.True(t, types.Equal(expected, varType.Type))
}

func TestParser_NestedTupleType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let p ((int, int), int) = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)

	inner := types.Tuple([]*types.Type{types.Int(), types.Int()})
	assert.True(t, types.Equal(types.Tuple([]*types.Type{inner, types.Int()}), varType.Type))
}

func TestParser_Nil(t *testing.T) {
	tokens := requireTokenize(t, `fun f () -> *int { return nil; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	assert.Equal(t, ir.OpNil, ret.List[0].Op)
}

func TestParser_LetRec(t *testing.T) {
	tokens := requireTokenize(t, `fun f () { let rec g = fun () -> int { return 0; }; g(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	// a lone let rec is a group of one
	require.Len(t, fun.Body().List, 2)
	group := fun.Body().List[0]
	assert.Equal(t, ir.OpRecGroup, group.Op)

	require.Len(t, group.List, 1)
	decl := group.List[0]
	assert.Equal(t, ir.OpDeclaration, decl.Op)
	assert.Equal(t, "g", decl.List[0].Ident())
	assert.Same(t, group, decl.Parent)
}

func TestParser_LetRecAnd(t *testing.T) {
	tokens := requireTokenize(t, `fun f () {
	let rec even fun(int) -> bool = fun (n int) -> bool { return odd(n - 1); }
	and odd = fun (n int) -> bool { return even(n - 1); }
	and third = fun () {};
	even(4);
}`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 2)
	group := fun.Body().List[0]
	assert.Equal(t, ir.OpRecGroup, group.Op)
	assert.Equal(t, 2, group.Pos.Line)
	assert.Equal(t, 2, group.Pos.Col)

	require.Len(t, group.List, 3)
	wantNames := []string{"even", "odd", "third"}
	wantLines := []int{2, 3, 4}
	for i, decl := range group.List {
		assert.Equal(t, ir.OpDeclaration, decl.Op)
		assert.Same(t, group, decl.Parent)
		assert.Equal(t, wantLines[i], decl.Pos.Line)

		require.Len(t, decl.List, 3)
		assert.Equal(t, wantNames[i], decl.List[0].Ident())
		assert.Equal(t, ir.OpFunction, decl.List[2].Op)
		assert.Same(t, decl, decl.List[2].Parent)
	}

	// only the first binding is annotated
	require.NotNil(t, group.List[0].List[1])
	assert.Equal(t, ir.OpType, group.List[0].List[1].Op)
	assert.Nil(t, group.List[1].List[1])
	assert.Nil(t, group.List[2].List[1])

	assert.Equal(t, ir.OpCall, fun.Body().List[1].Op)
}

func TestParser_LetRecAndErr(t *testing.T) {
	tests := []struct {
		name string
		test string
		msg  string
	}{
		{"and without rec", `fun f () { let x = 1 and y = 2; }`, "only allowed after let rec"},
		{"dangling and", `fun f () { let rec g = fun () {} and; }`, "expected identifier"},
		{"and missing equal", `fun f () { let rec g = fun () {} and h fun () {}; }`, ""},
		{"semicolon between bindings", `fun f () { let rec g = fun () {}; and h = fun () {}; }`, ""},
		{"missing final semicolon", `fun f () { let rec g = fun () {} and h = fun () {} }`, "expected semicolon"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			require.Error(t, err)
			if tt.msg != "" {
				assert.Contains(t, err.Error(), tt.msg)
			}
		})
	}
}

func TestParser_Bool(t *testing.T) {
	tests := []struct {
		name string
		test string
		want bool
	}{
		{"true", `fun () { return true; }`, true},
		{"false", `fun () { return false; }`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			e := ret.List[0]
			assert.Equal(t, ir.OpBool, e.Op)
			assert.Equal(t, tt.want, e.Val)
		})
	}
}

func TestParser_BoolType(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { let b bool = x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]

	require.Len(t, decl.List, 3)
	varType := decl.List[1]
	require.NotNil(t, varType)
	assert.True(t, types.Equal(types.Bool(), varType.Type))
}

func TestParser_Not(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return !x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpNot, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, "x", e.List[0].Ident())
}

func TestParser_Not_Nested(t *testing.T) {
	// prefix operators bind right, so !!x is !(!x)
	tokens := requireTokenize(t, `fun () { return !!x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	outer := ret.List[0]
	assert.Equal(t, ir.OpNot, outer.Op)

	require.Len(t, outer.List, 1)
	inner := outer.List[0]
	assert.Equal(t, ir.OpNot, inner.Op)

	require.Len(t, inner.List, 1)
	assert.Equal(t, "x", inner.List[0].Ident())
}

func TestParser_Not_ComparisonPrecedence(t *testing.T) {
	// !a == b parses as (!a) == b
	tokens := requireTokenize(t, `fun () { return !a == b; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpEqual, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpNot, e.List[0].Op)
	assert.Equal(t, "b", e.List[1].Ident())
}

func TestParser_Not_CallPrecedence(t *testing.T) {
	// !f() parses as !(f())
	tokens := requireTokenize(t, `fun () { return !f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpNot, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpCall, e.List[0].Op)
}

func TestParser_LogicalOperators(t *testing.T) {
	tests := []struct {
		name string
		op   string
		want ir.Op
	}{
		{"or", "||", ir.OpOr},
		{"and", "&&", ir.OpAnd},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return a %s b; }`, tt.op))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			e := ret.List[0]
			assert.Equal(t, tt.want, e.Op)

			require.Len(t, e.List, 2)
			assert.Equal(t, "a", e.List[0].Ident())
			assert.Equal(t, "b", e.List[1].Ident())
		})
	}
}

func TestParser_ComparisonOperators(t *testing.T) {
	tests := []struct {
		name string
		op   string
		want ir.Op
	}{
		{"equal", "==", ir.OpEqual},
		{"not equal", "!=", ir.OpNotEqual},
		{"less", "<", ir.OpLess},
		{"less or equal", "<=", ir.OpLessEqual},
		{"greater", ">", ir.OpGreater},
		{"greater or equal", ">=", ir.OpGreaterEqual},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return a %s b; }`, tt.op))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			e := ret.List[0]
			assert.Equal(t, tt.want, e.Op)

			require.Len(t, e.List, 2)
			assert.Equal(t, "a", e.List[0].Ident())
			assert.Equal(t, "b", e.List[1].Ident())
		})
	}
}

func TestParser_BitwiseOperators(t *testing.T) {
	tests := []struct {
		name string
		op   string
		want ir.Op
	}{
		{"and", "&", ir.OpBitAnd},
		{"or", "|", ir.OpBitOr},
		{"xor", "^", ir.OpBitXor},
		{"shift left", "<<", ir.OpShl},
		{"shift right", ">>", ir.OpShr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return a %s b; }`, tt.op))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			e := ret.List[0]
			assert.Equal(t, tt.want, e.Op)

			require.Len(t, e.List, 2)
			assert.Equal(t, "a", e.List[0].Ident())
			assert.Equal(t, "b", e.List[1].Ident())
		})
	}
}

func TestParser_BitNot(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return ~x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpBitNot, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, "x", e.List[0].Ident())
}

func TestParser_BitwisePrecedence(t *testing.T) {
	// each expression's root op, and the ops of its left and right operands
	tests := []struct {
		test  string
		root  ir.Op
		left  ir.Op
		right ir.Op
	}{
		{"a | b ^ c", ir.OpBitOr, ir.OpIdent, ir.OpBitXor},
		{"a ^ b | c", ir.OpBitOr, ir.OpBitXor, ir.OpIdent},
		{"a ^ b & c", ir.OpBitXor, ir.OpIdent, ir.OpBitAnd},
		{"a & b ^ c", ir.OpBitXor, ir.OpBitAnd, ir.OpIdent},
		{"a & b << c", ir.OpBitAnd, ir.OpIdent, ir.OpShl},
		{"a >> b & c", ir.OpBitAnd, ir.OpShr, ir.OpIdent},
		{"a << b + c", ir.OpShl, ir.OpIdent, ir.OpPlus},
		{"a - b >> c", ir.OpShr, ir.OpMinus, ir.OpIdent},
		{"a << b >> c", ir.OpShr, ir.OpShl, ir.OpIdent},
		{"a & 1 == 0", ir.OpEqual, ir.OpBitAnd, ir.OpInt},
		{"a == b | c", ir.OpEqual, ir.OpIdent, ir.OpBitOr},
		{"a || b | c", ir.OpOr, ir.OpIdent, ir.OpBitOr},
		{"a & b && c", ir.OpAnd, ir.OpBitAnd, ir.OpIdent},
		{"~a & b", ir.OpBitAnd, ir.OpBitNot, ir.OpIdent},
		{"~a * b", ir.OpTimes, ir.OpBitNot, ir.OpIdent},
		{"&a & b", ir.OpBitAnd, ir.OpRef, ir.OpIdent},
		{"a & &b", ir.OpBitAnd, ir.OpIdent, ir.OpRef},
		{"a & *b", ir.OpBitAnd, ir.OpIdent, ir.OpDeref},
	}

	for _, tt := range tests {
		t.Run(tt.test, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return %s; }`, tt.test))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			e := ret.List[0]
			assert.Equal(t, tt.root, e.Op)

			require.Len(t, e.List, 2)
			assert.Equal(t, tt.left, e.List[0].Op)
			assert.Equal(t, tt.right, e.List[1].Op)
		})
	}
}

func TestParser_BitNot_CallPrecedence(t *testing.T) {
	tokens := requireTokenize(t, `fun () { return ~f(x); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpBitNot, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpCall, e.List[0].Op)
}

func TestParser_LogicalPrecedence(t *testing.T) {
	// a || b && c parses as a || (b && c)
	tokens := requireTokenize(t, `fun () { return a || b && c; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpOr, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, "a", e.List[0].Ident())
	assert.Equal(t, ir.OpAnd, e.List[1].Op)
}

func TestParser_LogicalAssociativity(t *testing.T) {
	// a && b && c parses as (a && b) && c
	tokens := requireTokenize(t, `fun () { return a && b && c; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpAnd, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpAnd, e.List[0].Op)
	assert.Equal(t, "c", e.List[1].Ident())
}

func TestParser_ComparisonPrecedence(t *testing.T) {
	// a && b == c parses as a && (b == c)
	tokens := requireTokenize(t, `fun () { return a && b == c; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpAnd, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, "a", e.List[0].Ident())
	assert.Equal(t, ir.OpEqual, e.List[1].Op)
}

func TestParser_Comparison_ArithmeticPrecedence(t *testing.T) {
	// a + 1 < b * 2 parses as (a + 1) < (b * 2)
	tokens := requireTokenize(t, `fun () { return a + 1 < b * 2; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpLess, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpPlus, e.List[0].Op)
	assert.Equal(t, ir.OpTimes, e.List[1].Op)
}

func TestParser_Comparison_AcrossLogical(t *testing.T) {
	// comparisons separated by a logical operator are not a chain
	tokens := requireTokenize(t, `fun () { return a < b && b < c; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpAnd, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpLess, e.List[0].Op)
	assert.Equal(t, ir.OpLess, e.List[1].Op)
}

func TestParser_Comparison_Parenthesized(t *testing.T) {
	// parentheses make a comparison an operand of another comparison
	tokens := requireTokenize(t, `fun () { return (a < b) == c; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	e := ret.List[0]
	assert.Equal(t, ir.OpEqual, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpLess, e.List[0].Op)
	assert.Equal(t, "c", e.List[1].Ident())
}

func TestParser_ComparisonChainErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"same operator", `fun () { return a < b < c; }`},
		{"mixed operators", `fun () { return a == b != c; }`},
		{"through arithmetic", `fun () { return a < b + 1 > c; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Loop(t *testing.T) {
	tokens := requireTokenize(t, `fun () { loop { f(); g(); } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	loop := fun.Body().List[0]
	assert.Equal(t, ir.OpLoop, loop.Op)

	// the body stays a block of its own
	require.NotNil(t, loop.Body())
	assert.Equal(t, ir.OpBlock, loop.Body().Op)
	require.Len(t, loop.Body().List, 2)
	assert.Equal(t, ir.OpCall, loop.Body().List[0].Op)
	assert.Equal(t, ir.OpCall, loop.Body().List[1].Op)
}

func TestParser_Loop_Empty(t *testing.T) {
	tokens := requireTokenize(t, `fun () { loop {} }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	loop := fun.Body().List[0]
	assert.Equal(t, ir.OpLoop, loop.Op)
	assert.Empty(t, loop.Body().List)
}

func TestParser_Break(t *testing.T) {
	tokens := requireTokenize(t, `fun () { loop { break; } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	loop := fun.Body().List[0]

	require.Len(t, loop.Body().List, 1)
	brk := loop.Body().List[0]
	assert.Equal(t, ir.OpBreak, brk.Op)
	assert.Empty(t, brk.List)
}

func TestParser_Break_WithValue(t *testing.T) {
	tokens := requireTokenize(t, `fun () { loop { break 1; } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	loop := fun.Body().List[0]

	require.Len(t, loop.Body().List, 1)
	brk := loop.Body().List[0]
	assert.Equal(t, ir.OpBreak, brk.Op)
	require.Len(t, brk.List, 1)
	assert.Equal(t, ir.OpInt, brk.List[0].Op)
}

func TestParser_Loop_AsExpr(t *testing.T) {
	tokens := requireTokenize(t, `fun () -> int { return loop { break 1; }; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]
	assert.Equal(t, ir.OpReturn, ret.Op)

	require.Len(t, ret.List, 1)
	assert.Equal(t, ir.OpLoop, ret.List[0].Op)
}

func TestParser_Continue(t *testing.T) {
	tokens := requireTokenize(t, `fun () { loop { continue; } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	loop := fun.Body().List[0]

	require.Len(t, loop.Body().List, 1)
	cont := loop.Body().List[0]
	assert.Equal(t, ir.OpContinue, cont.Op)
	assert.Empty(t, cont.List)
}

func TestParser_LoopErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"loop missing block", `fun () { loop f(); }`},
		{"loop unclosed block", `fun () { loop { f(); }`},
		{"break missing semicolon", `fun () { loop { break } }`},
		{"continue missing semicolon", `fun () { loop { continue } }`},
		{"break value missing semicolon", `fun () { loop { break 1 } }`},
		{"loop statement missing semicolon", `fun () { loop { } f(); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Conditional(t *testing.T) {
	tokens := requireTokenize(t, `fun () { if x < 10 { f(); } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	cond := fun.Body().List[0]
	assert.Equal(t, ir.OpConditional, cond.Op)

	require.Len(t, cond.List, 3)
	assert.Equal(t, ir.OpLess, cond.List[0].Op)

	then := cond.List[1]
	require.NotNil(t, then)
	assert.Equal(t, ir.OpBlock, then.Op)
	require.Len(t, then.List, 1)
	assert.Equal(t, ir.OpCall, then.List[0].Op)

	// no else branch
	assert.Nil(t, cond.List[2])
}

func TestParser_Conditional_Else(t *testing.T) {
	tokens := requireTokenize(t, `fun () { if x { } else { f(); } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	cond := fun.Body().List[0]

	require.Len(t, cond.List, 3)
	alt := cond.List[2]
	require.NotNil(t, alt)
	assert.Equal(t, ir.OpBlock, alt.Op)
	require.Len(t, alt.List, 1)
	assert.Equal(t, ir.OpCall, alt.List[0].Op)
}

func TestParser_Conditional_Elif(t *testing.T) {
	// an elif is an else whose body is another conditional
	tokens := requireTokenize(t, `fun () { if a { } elif b { } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	cond := fun.Body().List[0]

	require.Len(t, cond.List, 3)
	assert.Equal(t, "a", cond.List[0].Ident())

	alt := cond.List[2]
	require.NotNil(t, alt)
	assert.Equal(t, ir.OpConditional, alt.Op)

	require.Len(t, alt.List, 3)
	assert.Equal(t, "b", alt.List[0].Ident())
	assert.Equal(t, ir.OpBlock, alt.List[1].Op)
	assert.Nil(t, alt.List[2])
}

func TestParser_Conditional_ElifChain(t *testing.T) {
	tokens := requireTokenize(t, `fun () { if a { } elif b { } elif c { } else { } }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	cond := fun.Body().List[0]

	require.Len(t, cond.List, 3)
	assert.Equal(t, "a", cond.List[0].Ident())

	first := cond.List[2]
	require.NotNil(t, first)
	assert.Equal(t, ir.OpConditional, first.Op)
	require.Len(t, first.List, 3)
	assert.Equal(t, "b", first.List[0].Ident())

	second := first.List[2]
	require.NotNil(t, second)
	assert.Equal(t, ir.OpConditional, second.Op)
	require.Len(t, second.List, 3)
	assert.Equal(t, "c", second.List[0].Ident())

	last := second.List[2]
	require.NotNil(t, last)
	assert.Equal(t, ir.OpBlock, last.Op)
}

func TestParser_Conditional_FollowingStmt(t *testing.T) {
	// a conditional statement ends in a semicolon like any other expression statement
	tokens := requireTokenize(t, `fun () { if a { } else { }; f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 2)
	assert.Equal(t, ir.OpConditional, fun.Body().List[0].Op)
	assert.Equal(t, ir.OpCall, fun.Body().List[1].Op)
	assert.Nil(t, fun.Body().Value())
}

func TestParser_Conditional_AsExpr(t *testing.T) {
	tokens := requireTokenize(t, `fun () { let x = if a { 1 } else { 2 }; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	decl := fun.Body().List[0]
	require.Len(t, decl.List, 3)

	cond := decl.List[2]
	assert.Equal(t, ir.OpConditional, cond.Op)
	require.Len(t, cond.List, 3)

	// each branch's trailing expression is that branch's value
	for _, branch := range cond.List[1:] {
		require.NotNil(t, branch)
		require.NotNil(t, branch.Value())
		assert.Equal(t, ir.OpInt, branch.Value().Op)
	}
}

func TestParser_Conditional_AsOperand(t *testing.T) {
	tokens := requireTokenize(t, `fun () -> int { return if a { 1 } else { 2 } + 1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	plus := ret.List[0]
	assert.Equal(t, ir.OpPlus, plus.Op)

	require.Len(t, plus.List, 2)
	assert.Equal(t, ir.OpConditional, plus.List[0].Op)
	assert.Equal(t, ir.OpInt, plus.List[1].Op)
}

func TestParser_ConditionalErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"missing condition", `fun () { if { } }`},
		{"missing then block", `fun () { if x f(); }`},
		{"elif missing condition", `fun () { if a { } elif { } }`},
		{"elif missing block", `fun () { if a { } elif b }`},
		{"else missing block", `fun () { if a { } else f(); }`},
		{"else if instead of elif", `fun () { if a { } else if b { } }`},
		{"elif after else", `fun () { if a { } else { } elif b { } }`},
		{"double else", `fun () { if a { } else { } else { } }`},
		{"else without if", `fun () { else { } }`},
		{"elif without if", `fun () { elif a { } }`},
		{"statement missing semicolon", `fun () { if a { } else { } f(); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_Cast(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return (int8) x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	ret := fun.Body().List[0]

	require.Len(t, ret.List, 1)
	cast := ret.List[0]
	assert.Equal(t, ir.OpCast, cast.Op)

	require.Len(t, cast.List, 2)
	typ := cast.List[0]
	operand := cast.List[1]

	assert.Equal(t, ir.OpType, typ.Op)
	assert.True(t, types.Equal(types.Int8(), typ.Type))
	assert.Equal(t, ir.OpIdent, operand.Op)
	assert.Equal(t, "x", operand.Ident())
}

func TestParser_Cast_Types(t *testing.T) {
	tests := []struct {
		typ  string
		want *types.Type
	}{
		{"uint64", types.Uint64()},
		{"bool", types.Bool()},
		{"*uint8", types.Pointer(types.Uint8())},
		{"(int16, uint32)", types.Tuple([]*types.Type{types.Int16(), types.Uint32()})},
		{"fun (int) -> int", types.Function([]*types.Type{types.Int()}, types.Int())},
	}

	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return (%s) x; }`, tt.typ))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			cast := ret.List[0]
			assert.Equal(t, ir.OpCast, cast.Op)

			require.Len(t, cast.List, 2)
			assert.True(t, types.Equal(tt.want, cast.List[0].Type),
				"want %v, got %v", tt.want, cast.List[0].Type)
		})
	}
}

func TestParser_Cast_BinaryPrecedence(t *testing.T) {
	// (int8) x + 1 parses as ((int8) x) + 1
	tokens := requireTokenize(t, `fun main () -> int { return (int8) x + 1; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpPlus, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpCast, e.List[0].Op)
	assert.Equal(t, ir.OpInt, e.List[1].Op)
}

func TestParser_Cast_CallPrecedence(t *testing.T) {
	// (int8) f() parses as (int8) (f())
	tokens := requireTokenize(t, `fun main () -> int { return (int8) f(); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCast, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpCall, e.List[1].Op)
}

func TestParser_Cast_OfPrefixOperator(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return (int8) -x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCast, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpNegate, e.List[1].Op)
}

func TestParser_Cast_UnderPrefixOperator(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return -(int8) x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpNegate, e.Op)

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpCast, e.List[0].Op)
}

func TestParser_Cast_Nested(t *testing.T) {
	// casts bind right, so (int8) (uint16) x is (int8) ((uint16) x)
	tokens := requireTokenize(t, `fun main () -> int { return (int8) (uint16) x; }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	outer := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCast, outer.Op)

	require.Len(t, outer.List, 2)
	assert.True(t, types.Equal(types.Int8(), outer.List[0].Type))
	inner := outer.List[1]
	assert.Equal(t, ir.OpCast, inner.Op)

	require.Len(t, inner.List, 2)
	assert.True(t, types.Equal(types.Uint16(), inner.List[0].Type))
	assert.Equal(t, "x", inner.List[1].Ident())
}

func TestParser_Cast_ParenthesizedOperand(t *testing.T) {
	tokens := requireTokenize(t, `fun main () -> int { return (int8) (x + 1); }`)

	funcs, err := ParseProgram(tokens)
	require.NoError(t, err)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, ir.OpCast, e.Op)

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpPlus, e.List[1].Op)
}

func TestParser_Cast_UnitShapedParensStayExpressions(t *testing.T) {
	// a unit-shaped type with no operand after it is the unit or tuple expression it's spelled like
	tests := []struct {
		name string
		expr string
		want ir.Op
	}{
		{"parenthesized unit", `(())`, ir.OpUnit},
		{"tuple of units", `((), ())`, ir.OpTuple},
		{"call with unit argument", `f(())`, ir.OpCall},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, fmt.Sprintf(`fun () { return %s; }`, tt.expr))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.Len(t, fun.Body().List, 1)
			ret := fun.Body().List[0]

			require.Len(t, ret.List, 1)
			assert.Equal(t, tt.want, ret.List[0].Op)
		})
	}
}

func TestParser_CastErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"missing operand", `fun () { return (int8); }`},
		{"missing operand at end of block", `fun () { return (int8) }`},
		{"missing closing paren", `fun () { return (int8 x; }`},
		{"bad type", `fun () { return (*) x; }`},
		{"bad operand", `fun () { return (int8) +; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := requireTokenize(t, tt.test)
			_, err := ParseProgram(tokens)
			assert.Error(t, err)
		})
	}
}

func TestParser_CastErr_PointsAtOperand(t *testing.T) {
	// the operand is missing at column 23, past where the parenthesis stops parsing as an expression
	tokens := requireTokenize(t, `fun () { return (int8); }`)

	_, err := ParseProgram(tokens)
	require.Error(t, err)

	diagErr, ok := errors.AsType[*diagnostic.Error](err)
	require.True(t, ok)
	assert.Equal(t, 1, diagErr.Pos().Line)
	assert.Equal(t, 23, diagErr.Pos().Col)
}

func requireTokenize(t *testing.T, input string) *lexer.TokenList {
	tokens, err := lexer.Tokenize(strings.NewReader(input))
	require.NoError(t, err)
	return tokens
}

func TestParser_IntegerTypes(t *testing.T) {
	tests := []struct {
		typ  string
		want *types.Type
	}{
		{"int", types.Int()},
		{"int8", types.Int8()},
		{"int16", types.Int16()},
		{"int32", types.Int32()},
		{"int64", types.Int64()},
		{"uint", types.Uint()},
		{"uint8", types.Uint8()},
		{"uint16", types.Uint16()},
		{"uint32", types.Uint32()},
		{"uint64", types.Uint64()},
		{"*uint8", types.Pointer(types.Uint8())},
		{"(int8, uint64)", types.Tuple([]*types.Type{types.Int8(), types.Uint64()})},
		{"fun (int16) -> uint32", types.Function([]*types.Type{types.Int16()}, types.Uint32())},
	}

	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			// each type is tested as the result type of an empty function
			tokens := requireTokenize(t, fmt.Sprintf(`fun () -> %s {}`, tt.typ))

			funcs, err := ParseProgram(tokens)
			require.NoError(t, err)

			require.Len(t, funcs, 1)
			fun := funcs[0]

			require.NotNil(t, fun.Signature)
			require.NotNil(t, fun.Signature.Result)
			assert.True(t, types.Equal(tt.want, fun.Signature.Result.Type),
				"want %v, got %v", tt.want, fun.Signature.Result.Type)
		})
	}
}

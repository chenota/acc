package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chenota/acc/internal/ir"
	"github.com/chenota/acc/internal/lexer"
	"github.com/chenota/acc/internal/parser"
	"github.com/chenota/acc/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalyze_Basic(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.NotNil(t, fun.Sym)
	assert.Equal(t, "main", fun.Sym.Name)

	require.Len(t, fun.Body().List, 1)
	e := fun.Body().List[0].List[0]
	assert.Equal(t, types.Int(), e.Type)
}

func TestAnalyze_ParamTypes(t *testing.T) {
	funcs := mustAnalyze(t, `fun main (x int, y int) -> int { return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	// each param node should carry the type pulled up from its type node
	require.Len(t, fun.Signature.Params, 2)
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[0].Type))
	assert.True(t, types.Equal(types.Int(), fun.Signature.Params[1].Type))

	// and those types should be reflected in the function's own type
	require.NotNil(t, fun.Type)
	want := types.Function([]*types.Type{types.Int(), types.Int()}, types.Int())
	assert.True(t, types.Equal(want, fun.Type))
}

func TestAnalyze_NoReturnType(t *testing.T) {
	// not main, which is required to return int
	funcs := mustAnalyze(t, `fun f (x int, y int) { return; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	// and those types should be reflected in the function's own type
	require.NotNil(t, fun.Type)
	want := types.Function([]*types.Type{types.Int(), types.Int()}, types.Unit())
	assert.True(t, types.Equal(want, fun.Type))
}

func TestAnalyze_MissingReturn(t *testing.T) {
	_, err := analyzeSrc(t, `fun f () -> int { let x = 1; }`)

	assert.Error(t, err)
}

func TestAnalyze_UnitFunction_NeedsNoReturn(t *testing.T) {
	// control falling off the end of a unit function is an implicit return
	funcs := mustAnalyze(t, `fun f (x *int) { *x = 15; }`)

	// no statement is synthesized to stand in for the implicit return
	require.Len(t, funcs, 1)
	require.Len(t, funcs[0].Body().List, 1)
	assert.Equal(t, ir.OpAssignment, funcs[0].Body().List[0].Op)
}

func TestAnalyze_MainMustReturnInt(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () { }`)

	assert.Error(t, err)
}

func TestAnalyze_NoReturnType_Err(t *testing.T) {
	_, err := analyzeSrc(t, `fun main (x int, y int) -> int { return; }`)

	assert.Error(t, err)
}

func TestAnalyze_CallAsStmt(t *testing.T) {
	funcs := mustAnalyze(t, `fun f () -> int { return 5; } fun main (x int, y int) -> int { f(); return x + y; }`)

	require.Len(t, funcs, 2)
	fun := funcs[1]

	require.Len(t, fun.Body().List, 2)
	call := fun.Body().List[0]

	assert.True(t, types.Equal(types.Int(), call.Type))
}

func TestAnalyze_NonCallExprStmt_Err(t *testing.T) {
	// the parser accepts any expression as a statement, so analysis has to reject the rest
	_, err := analyzeSrc(t, `fun main () -> int { let x = 1; x + 1; return x; }`)

	assert.Error(t, err)
}

func TestAnalyze_UnreachableAfterReturn_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"return after return", `fun main () -> int { return 1; return 2; }`},
		{"trailing value after return", `fun main () -> int { return 1; 2 }`},
		{"declaration after return", `fun main () -> int { return 1; let x = 2; }`},
		{"assignment after return", `fun main () -> int { let x = 1; return x; x = 2; }`},
		{"call after empty return", `fun f () { } fun g () { return; f(); } fun main () -> int { return 0; }`},
		{"return after diverging conditional", `fun f (b bool) -> int { if b { return 1; } else { return 2; }; return 3; } fun main () -> int { return 0; }`},
		{"trailing call after empty return", `fun f () { } fun g () { return; f() } fun main () -> int { return 0; }`},
		{"inside lambda", `fun main () -> int { let f = fun () -> int { return 1; 2 }; return f(); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unreachable code")
		})
	}
}

func TestAnalyze_TrailingValue(t *testing.T) {
	// a trailing value stands in for the return, so there's no missing return error
	funcs := mustAnalyze(t, `fun main () -> int { let x = 1; x + 1 }`)

	require.Len(t, funcs, 1)
	body := funcs[0].Body()

	value := body.Value()
	require.NotNil(t, value)
	assert.True(t, types.Equal(types.Int(), value.Type))

	// the value resolves the local declared before it
	require.Len(t, value.List, 2)
	assert.Same(t, body.Stmts()[0].Sym, value.List[0].Sym)
}

func TestAnalyze_TrailingValue_Lambda(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let f = fun (y int) -> int { y * 2 }; return f(1); }`)

	lambda := funcByLabel(t, funcs, "main.func0")
	value := lambda.Body().Value()
	require.NotNil(t, value)
	assert.True(t, types.Equal(types.Int(), value.Type))
}

func TestAnalyze_TrailingValue_Unit(t *testing.T) {
	// a unit function can hand back the result of a unit call
	mustAnalyze(t, `fun f () { } fun g () { f() } fun main () -> int { g(); return 0; }`)
}

func TestAnalyze_TrailingValue_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"value in unit function", `fun f () { 1 } fun main () -> int { return 0; }`},
		{"tuple for int", `fun main () -> int { (1, 2) }`},
		{"int for tuple", `fun f () -> (int, int) { 1 } fun main () -> int { return 0; }`},
		{"overflowing literal", `fun main () -> int { 9_223_372_036_854_775_808 }`},
		{"undeclared variable", `fun main () -> int { x }`},
		{"variable from another function", `fun f () -> int { let x = 1; return x; } fun main () -> int { x }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_DuplicateParam(t *testing.T) {
	_, err := analyzeSrc(t, `fun main (x int, x int) -> int { return 0; }`)

	assert.Error(t, err)
}

func TestAnalyze_Overflow(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { return 9_223_372_036_854_775_808; }`)

	assert.Error(t, err)
}

func TestAnalyze_SimpleBop(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { return 1 + 2 * 3; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.Len(t, fun.Body().List, 1)
	bopExpr := fun.Body().List[0].List[0]

	assert.Equal(t, types.Int(), bopExpr.Type)
	assert.Equal(t, types.Int(), bopExpr.List[0].Type)
	assert.Equal(t, types.Int(), bopExpr.List[1].Type)
}

func TestAnalyze_BopInvalidType(t *testing.T) {
	_, err := analyzeSrc(t, `fun f () {} fun main () -> int { let x = 10; let y = &x + &x; return 0; }`)

	require.Error(t, err)
}

func TestAnalyze_VariableDeclaration(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int = 10; return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.Len(t, fun.Body().List, 2)
	decl := fun.Body().List[0]
	require.NotNil(t, decl.Sym)
	assert.Equal(t, types.Int(), decl.Sym.Type)
	assert.Equal(t, "x", decl.Sym.Name)

	e := decl.List[2]
	require.NotNil(t, e)
	assert.Equal(t, types.Int(), e.Type)
}

func TestAnalyze_VariableDeclaration_Inference(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 10; return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.Len(t, fun.Body().List, 2)
	decl := fun.Body().List[0]
	require.NotNil(t, decl.Sym)
	assert.Equal(t, types.Int(), decl.Sym.Type)
	assert.Equal(t, "x", decl.Sym.Name)

	e := decl.List[2]
	require.NotNil(t, e)
	assert.Equal(t, types.Int(), e.Type)
}

func TestAnalyze_VariableDeclaration_Redeclare(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { let x = 10; let x = 15; return 0; }`)

	require.Error(t, err)
}

func TestAnalyze_VariableUsage(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 10; return x; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.Len(t, fun.Body().List, 2)
	ret := fun.Body().List[1]

	require.NotNil(t, ret)
	require.Len(t, ret.List, 1)
	e := ret.List[0]

	require.NotNil(t, e)
	assert.Equal(t, types.Int(), e.Type)
	assert.Equal(t, fun.Body().List[0].Sym, e.Sym)
}

func TestAnalyze_VariableUsage_BeforeDeclared(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { return x; }`)

	require.Error(t, err)
}

func TestAnalyze_Assignment(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int = 10; x = 15; return x; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.NotNil(t, fun.Type)
	assert.Equal(t, types.Function(nil, types.Int()), fun.Type)

	require.Len(t, fun.Body().List, 3)
	decl := fun.Body().List[0]
	assign := fun.Body().List[1]
	assert.Equal(t, decl.Sym, assign.List[0].Sym)
}

func TestAnalyze_Assignment_BeforeDeclared(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { x = 15; return x; }`)

	require.Error(t, err)
}

func TestAnalyze_Assignment_InvalidLvalue(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"integer literal", `fun main () -> int { 1 = 2; return 0; }`},
		{"arithmetic expression", `fun main () -> int { let x int = 1; x + 1 = 2; return 0; }`},
		{"negation", `fun main () -> int { let x int = 1; -x = 2; return 0; }`},
		{"global function", `fun f () { } fun main () -> int { f = fun () { }; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Assignment_LocalBoundToGlobal(t *testing.T) {
	mustAnalyze(t, `fun f () { } fun main () -> int { let g = f; g = fun () { }; return 0; }`)
}

func TestAnalyze_Negation(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = -10; return -x; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 2)
	ret := fun.Body().List[1]

	require.NotNil(t, ret)
	require.Len(t, ret.List, 1)
	e := ret.List[0]

	require.NotNil(t, e)
	assert.Equal(t, types.Int(), e.Type)
}

func TestAnalyze_AssignmentOp(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int = 10; x += 15; return x; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 3)
	decl := fun.Body().List[0]
	assign := fun.Body().List[1]
	assert.Equal(t, decl.Sym, assign.List[0].Sym)
}

func TestAnalyze_AssignmentOp_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"pointer target", `fun main () -> int { let b int = 1; let p *int = &b; p += p; return 0; }`},
		{"pointer target with nil", `fun main () -> int { let p *int = nil; p += nil; return 0; }`},
		{"pointer target through a deref", `fun main () -> int { let b int = 1; let p *int = &b; let q **int = &p; *q += *q; return 0; }`},
		{"tuple target", `fun main () -> int { let t (int, int) = (1, 2); t += t; return 0; }`},
		{"subtraction on a pointer", `fun main () -> int { let b int = 1; let p *int = &b; p -= p; return 0; }`},
		{"multiplication on a pointer", `fun main () -> int { let b int = 1; let p *int = &b; p *= p; return 0; }`},
		{"division on a pointer", `fun main () -> int { let b int = 1; let p *int = &b; p /= p; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Call(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (x int) -> int { return x; } fun main () -> int { return f(1); }`)

	require.Len(t, funcs, 2)
	f := funcs[0]
	main := funcs[1]

	require.Len(t, main.Body().List, 1)
	ret := main.Body().List[0]
	require.Len(t, ret.List, 1)
	call := ret.List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	// the call expression takes the callee's result type
	assert.True(t, types.Equal(types.Int(), call.Type))

	// callee resolves to the function's symbol and function type
	require.Len(t, call.List, 2)
	callee := call.List[0]
	require.NotNil(t, callee.Sym)
	assert.Equal(t, f.Sym, callee.Sym)
	assert.True(t, types.Equal(types.Function([]*types.Type{types.Int()}, types.Int()), callee.Type))

	// the untyped literal argument is resolved to the parameter type
	assert.True(t, types.Equal(types.Int(), call.List[1].Type))
}

func TestAnalyze_Call_ZeroArgs(t *testing.T) {
	funcs := mustAnalyze(t, `fun f () -> int { return 0; } fun main () -> int { return f(); }`)

	require.Len(t, funcs, 2)
	main := funcs[1]

	require.Len(t, main.Body().List, 1)
	call := main.Body().List[0].List[0]
	assert.Equal(t, ir.OpCall, call.Op)

	require.Len(t, call.List, 1)
	assert.True(t, types.Equal(types.Int(), call.Type))
}

func TestAnalyze_CallErr(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"non-function callee", `fun main () -> int { let x int = 1; return x(1); }`},
		{"too few args", `fun f (x int) -> int { return x; } fun main () -> int { return f(); }`},
		{"too many args", `fun f (x int) -> int { return x; } fun main () -> int { return f(1, 2); }`},
		{"undefined callee", `fun main () -> int { return g(1); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_ForwardReference(t *testing.T) {
	// main calls f, which is declared after main
	funcs := mustAnalyze(t, `fun main () -> int { return f(1); } fun f (x int) -> int { return x; }`)

	require.Len(t, funcs, 2)
	main := funcs[0]
	f := funcs[1]

	// the forward call actually resolved to the later function's symbol
	require.Len(t, main.Body().List, 1)
	call := main.Body().List[0].List[0]
	require.Equal(t, ir.OpCall, call.Op)
	require.Len(t, call.List, 2)
	assert.Equal(t, f.Sym, call.List[0].Sym)
}

func TestAnalyze_DuplicateFunction(t *testing.T) {
	_, err := analyzeSrc(t, `fun f () -> int { return 0; } fun f () -> int { return 1; } fun main () -> int { return 0; }`)

	require.Error(t, err)
}

func TestAnalyze_Reference(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int = 10; let p = &x; return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 3)
	decl := fun.Body().List[1]

	require.Len(t, decl.List, 3)
	ref := decl.List[2]
	assert.Equal(t, ir.OpRef, ref.Op)

	// &x on an int variable yields *int
	require.NotNil(t, ref.Type)
	assert.True(t, types.Equal(types.Pointer(types.Int()), ref.Type))
}

func TestAnalyze_Deref(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int = 10; let p = &x; return *p; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	require.Len(t, fun.Body().List, 3)
	ret := fun.Body().List[2]

	require.Len(t, ret.List, 1)
	deref := ret.List[0]
	assert.Equal(t, ir.OpDeref, deref.Op)

	// *p where p is *int yields the base type int
	require.NotNil(t, deref.Type)
	assert.True(t, types.Equal(types.Int(), deref.Type))
}

func TestAnalyze_Deref_NonPointer(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { let x int = 10; return *x; }`)

	assert.Error(t, err)
}

func TestAnalyze_Reference_NonLValue(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { let x int = 1; let p = &(x + 1); return 0; }`)

	assert.Error(t, err)
}

func TestAnalyze_Reference_GlobalFunction(t *testing.T) {
	_, err := analyzeSrc(t, `fun f () { } fun main () -> int { let p = &f; return 0; }`)

	assert.Error(t, err)
}

func TestAnalyze_GlobalName(t *testing.T) {
	funcs := mustAnalyze(t, `fun f () -> int { return 0; }`)

	require.Len(t, funcs, 1)
	fun := funcs[0]

	// a named global is registered as a function symbol under that name
	assert.Equal(t, "f", fun.Signature.Name.Ident())
	assert.Equal(t, "f", fun.Signature.Label)
	require.NotNil(t, fun.Sym)
	assert.Equal(t, "f", fun.Sym.Name)
	assert.Equal(t, ir.SymFunc, fun.Sym.Kind)
}

func TestAnalyze_GlobalMissingName_Err(t *testing.T) {
	_, err := analyzeSrc(t, `fun () -> int { return 0; }`)

	assert.Error(t, err)
}

func TestAnalyze_LambdaUnnamed(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let f fun (int) -> int = fun (x int) -> int { return x; }; return f(1); }`)

	require.Len(t, funcs, 2)
	lambda := funcs[1]
	require.Equal(t, ir.OpFunction, lambda.Op)
	require.NotNil(t, lambda.Signature)

	// the lambda carries no name of its own
	assert.Nil(t, lambda.Signature.Name)
	assert.Equal(t, "main.func0", lambda.Signature.Label)
}

func TestAnalyze_LiftsLambdas(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let f fun () -> int = fun () -> int { let g fun () -> int = fun () -> int { return 1; }; return g(); }; return f(); }`)

	// globals come first, then every lambda the program contains
	require.Len(t, funcs, 3)
	assert.Equal(t, "main", funcs[0].Signature.Label)
	assert.Equal(t, "main.func0", funcs[1].Signature.Label)
	assert.Equal(t, "main.func0.func0", funcs[2].Signature.Label)

	// lifting exposes the lambdas without detaching them from the tree they came from
	require.Len(t, funcs[0].Body().List, 2)
	decl := funcs[0].Body().List[0]
	require.Len(t, decl.List, 3)
	assert.Same(t, funcs[1], decl.List[2])
}

func TestAnalyze_LambdaNamed_Err(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { let f fun (int) -> int = fun g (x int) -> int { return x; }; return f(1); }`)

	assert.Error(t, err)
}

func TestAnalyze_Capture(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 10; let f fun (int) -> int = fun (y int) -> int { return x + y; }; return f(2); }`)

	require.Len(t, funcs, 2)
	main := funcs[0]
	lambda := funcByLabel(t, funcs, "main.func0")

	// x lives in main, so the lambda closes over it
	assert.Equal(t, []string{"x"}, captureNames(lambda))

	// and main itself, which owns x and f, closes over nothing
	assert.Empty(t, captureNames(main))

	// an ordinary let binds the lambda's value, not the lambda itself
	assert.Nil(t, lambda.RecSyms())
}

func TestAnalyze_Capture_LambdaParam(t *testing.T) {
	funcs := mustAnalyze(t, `fun adderFactory (x int) -> fun (int) -> int { return fun (y int) -> int { return x + y; }; }`)

	require.Len(t, funcs, 2)
	factory := funcs[0]
	lambda := funcByLabel(t, funcs, "adderFactory.func0")

	// x is the factory's param and y is the lambda's own, so only x crosses the boundary
	assert.Equal(t, []string{"x"}, captureNames(lambda))
	assert.Empty(t, captureNames(factory))
}

func TestAnalyze_Capture_Transitive(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 10; let f fun () -> int = fun () -> int { let g fun () -> int = fun () -> int { return x; }; return g(); }; return f(); }`)

	require.Len(t, funcs, 3)
	main := funcs[0]
	outer := funcByLabel(t, funcs, "main.func0")
	inner := funcByLabel(t, funcs, "main.func0.func0")

	// the middle lambda builds the inner one's environment, so it needs x too
	assert.Equal(t, []string{"x"}, captureNames(inner))
	assert.Equal(t, []string{"x"}, captureNames(outer))
	assert.Empty(t, captureNames(main))
}

func TestAnalyze_Capture_AssignedVariable(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 10; let f fun () -> int = fun () -> int { x = 5; return x; }; return f(); }`)

	require.Len(t, funcs, 2)
	lambda := funcByLabel(t, funcs, "main.func0")

	// writing to an outer variable captures it just as reading does
	assert.Equal(t, []string{"x"}, captureNames(lambda))
}

func TestAnalyze_Capture_Recursion(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (n int) -> int { return f(n); }`)

	require.Len(t, funcs, 1)

	// a function naming itself must not end up capturing itself
	assert.Empty(t, captureNames(funcs[0]))
}

func TestAnalyze_Tuple(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x (int, ()) = (5, ()); return x.0; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 2)
	e := f.Body().List[0]

	require.Len(t, e.List, 3)
	assert.True(t, types.Equal(e.List[2].Type, types.Tuple([]*types.Type{types.Int(), types.Unit()})))
}

func TestAnalyze_Tuple_Inference(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = (5, ()); return x.0; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 2)
	e := f.Body().List[0]

	require.Len(t, e.List, 3)
	assert.True(t, types.Equal(e.List[2].Type, types.Tuple([]*types.Type{types.Int(), types.Unit()})))
}

func TestAnalyze_Tuple_Direct(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { return (1, 2).0; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 1)
	e := f.Body().List[0]

	require.Len(t, e.List, 1)
	dot := e.List[0]

	// an unhinted tuple literal resolves its own elements, so the projection is a concrete int
	require.Len(t, dot.List, 2)
	assert.True(t, types.Equal(dot.List[0].Type, types.Tuple([]*types.Type{types.Int(), types.Int()})))
	assert.True(t, types.Equal(dot.Type, types.Int()))
}

func TestAnalyze_Tuple_Nested(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = ((1, 2), 3); return x.1; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 2)
	e := f.Body().List[0]

	require.Len(t, e.List, 3)
	inner := types.Tuple([]*types.Type{types.Int(), types.Int()})
	assert.True(t, types.Equal(e.List[2].Type, types.Tuple([]*types.Type{inner, types.Int()})))
}

func TestAnalyze_Tuple_LValue(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (x (int, ())) { x.0 = 15; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 1)
	e := f.Body().List[0]

	require.Len(t, e.List, 2)
	assert.Equal(t, ir.OpDot, e.List[0].Op)
	assert.True(t, types.Equal(e.List[1].Type, types.Int()))
}

func TestAnalyze_Tuple_Ref(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (x (int, ())) -> int { let y = &x.0; return *y; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 2)
	e := f.Body().List[1]

	require.Len(t, e.List, 1)
	assert.Equal(t, ir.OpDeref, e.List[0].Op)
	assert.True(t, types.Equal(e.List[0].Type, types.Int()))
}

func TestAnalyze_Tuple_Dot_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"field past end", `fun main () -> int { let x (int,) = (1,); return x.1; }`},
		{"field past end of larger tuple", `fun main () -> int { let x (int, int) = (1, 2); return x.2; }`},
		{"field beyond int64", `fun main () -> int { let x (int,) = (1,); return x.99999999999999999999; }`},
		{"named field", `fun main () -> int { let y int = 0; let x (int, int) = (1, 2); return x.y; }`},
		{"dot on non-tuple", `fun main () -> int { let x int = 1; return x.0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Nil(t *testing.T) {
	funcs := mustAnalyze(t, `fun f () -> *int { return nil; }`)

	require.Len(t, funcs, 1)
	f := funcs[0]

	require.Len(t, f.Body().List, 1)
	ret := f.Body().List[0]

	require.Len(t, ret.List, 1)
	assert.Equal(t, ir.OpNil, ret.List[0].Op)
	assert.True(t, types.Equal(ret.List[0].Type, types.Pointer(types.Int())))
}

func TestAnalyze_Nil_Assignment(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let b int = 1; let a *int = &b; a = nil; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 4)
	assign := main.Body().List[2]
	require.Equal(t, ir.OpAssignment, assign.Op)

	// the target's type is what reaches the nil on the right
	require.Len(t, assign.List, 2)
	assert.Equal(t, ir.OpNil, assign.List[1].Op)
	assert.True(t, types.Equal(types.Pointer(types.Int()), assign.List[1].Type))
}

func TestAnalyze_Nil_CallArgument(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (p *int) -> int { return 0; } fun main () -> int { return f(nil); }`)

	require.Len(t, funcs, 2)
	main := funcs[1]

	require.Len(t, main.Body().List, 1)
	call := main.Body().List[0].List[0]
	require.Equal(t, ir.OpCall, call.Op)

	// the parameter is what this position expects of the argument
	require.Len(t, call.List, 2)
	assert.Equal(t, ir.OpNil, call.List[1].Op)
	assert.True(t, types.Equal(types.Pointer(types.Int()), call.List[1].Type))
}

func TestAnalyze_Nil_TupleElement(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let t (*int, int) = (nil, 7); return t.1; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	decl := main.Body().List[0]

	// the annotation's first component is pushed down into the nil sitting at that position
	require.Len(t, decl.List, 3)
	tuple := decl.List[2]
	require.Equal(t, ir.OpTuple, tuple.Op)

	require.Len(t, tuple.List, 2)
	assert.Equal(t, ir.OpNil, tuple.List[0].Op)
	assert.True(t, types.Equal(types.Pointer(types.Int()), tuple.List[0].Type))
	assert.True(t, types.Equal(types.Tuple([]*types.Type{types.Pointer(types.Int()), types.Int()}), tuple.Type))
}

func TestAnalyze_Nil_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"no annotation to settle on", `fun main () -> int { let a = nil; return 0; }`},
		{"no annotation on enclosing tuple", `fun main () -> int { let t = (nil, 1); return t.1; }`},
		{"int annotation", `fun main () -> int { let a int = nil; return a; }`},
		{"int component of tuple annotation", `fun main () -> int { let t (int, int) = (nil, 1); return t.1; }`},
		{"function annotation", `fun main () -> int { let f fun () -> int = nil; return 0; }`},
		{"returned from int function", `fun main () -> int { return nil; }`},
		{"int parameter", `fun f (x int) -> int { return x; } fun main () -> int { return f(nil); }`},
		{"arithmetic operand", `fun main () -> int { let a = nil + 1; return 0; }`},
		{"dereferenced", `fun main () -> int { return *nil; }`},
		{"called", `fun main () -> int { return nil(); }`},
		{"address taken", `fun main () -> int { let a **int = &nil; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_LetRec(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let rec g = fun (n int) -> int { return g(n); }; return g(1); }`)

	require.Len(t, funcs, 2)
	main := funcs[0]
	lambda := funcByLabel(t, funcs, "main.func0")

	// the binding takes the lambda's type and is fixed as a constant
	require.Len(t, main.Body().List, 2)
	group := main.Body().List[0]
	require.Len(t, group.List, 1)
	decl := group.List[0]
	require.NotNil(t, decl.Sym)
	assert.True(t, decl.Sym.Attribute(ir.SAConst))
	assert.True(t, types.Equal(types.Function([]*types.Type{types.Int()}, types.Int()), decl.Sym.Type))

	// g lives in main, so the lambda naming itself closes over g
	assert.Equal(t, []string{"g"}, captureNames(lambda))
	assert.Empty(t, captureNames(main))

	// the lambda knows which binding names it
	assert.Equal(t, []*ir.Sym{decl.Sym}, lambda.RecSyms())
}

func TestAnalyze_LetRec_Annotated(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let rec g fun (int) -> int = fun (n int) -> int { return g(n); }; return g(1); }`)

	require.Len(t, funcs, 2)
	decl := funcs[0].Body().List[0].List[0]
	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Function([]*types.Type{types.Int()}, types.Int()), decl.Sym.Type))
}

func TestAnalyze_LetRec_Transitive(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let rec g = fun () -> int { let h = fun () -> int { return g(); }; return h(); }; return g(); }`)

	require.Len(t, funcs, 3)
	main := funcs[0]
	outer := funcByLabel(t, funcs, "main.func0")
	inner := funcByLabel(t, funcs, "main.func0.func0")

	// the recursive lambda builds the inner one's environment, so it needs g too
	assert.Equal(t, []string{"g"}, captureNames(inner))
	assert.Equal(t, []string{"g"}, captureNames(outer))
	assert.Empty(t, captureNames(main))
}

func TestAnalyze_LetRec_NotRecursiveWithoutRec(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> int { let g = fun () -> int { return g(); }; return g(); }`)

	assert.Error(t, err)
}

func TestAnalyze_LetRec_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"non-function literal", `fun main () -> int { let rec x = 1; return x; }`},
		{"self-referencing value", `fun main () -> int { let rec x int = x + 1; return x; }`},
		{"function through a variable", `fun f () -> int { return 0; } fun main () -> int { let rec g = f; return g(); }`},
		{"mismatched annotation", `fun main () -> int { let rec g fun () -> int = fun (n int) -> int { return g(n); }; return 0; }`},
		{"re-declared", `fun main () -> int { let g = 1; let rec g = fun () -> int { return g(); }; return 0; }`},
		{"body type error", `fun main () -> int { let rec g = fun () -> int { return g(1); }; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_LetRec_Immutable_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"assignment after declaration", `fun main () -> int { let rec g = fun () -> int { return g(); }; g = fun () -> int { return 0; }; return 0; }`},
		{"assignment inside own body", `fun main () -> int { let rec g = fun () -> int { g = fun () -> int { return 0; }; return g(); }; return 0; }`},
		{"reference", `fun main () -> int { let rec g = fun () -> int { return g(); }; let p = &g; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_LetRec_CopyIsMutable(t *testing.T) {
	// only the rec binding itself is fixed; a copy of it is an ordinary local
	mustAnalyze(t, `fun main () -> int { let rec g = fun () -> int { return g(); }; let h = g; h = fun () -> int { return 0; }; return h(); }`)
}

func TestAnalyze_LetRecAnd(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int {
	let rec even = fun (n int) -> bool { if n == 0 { true } else { odd(n - 1) } }
	and odd = fun (n int) -> bool { if n == 0 { false } else { even(n - 1) } };
	if even(4) { 1 } else { 0 }
}`)

	require.Len(t, funcs, 3)
	main := funcs[0]
	even := funcByLabel(t, funcs, "main.func0")
	odd := funcByLabel(t, funcs, "main.func1")

	group := main.Body().List[0]
	require.Len(t, group.List, 2)
	evenSym := group.List[0].Sym
	oddSym := group.List[1].Sym
	require.NotNil(t, evenSym)
	require.NotNil(t, oddSym)

	boolPred := types.Function([]*types.Type{types.Int()}, types.Bool())
	for _, sym := range []*ir.Sym{evenSym, oddSym} {
		assert.True(t, sym.Attribute(ir.SAConst))
		assert.True(t, types.Equal(boolPred, sym.Type))
	}

	// each lambda names the other, and both live in main
	assert.Equal(t, []string{"odd"}, captureNames(even))
	assert.Equal(t, []string{"even"}, captureNames(odd))
	assert.Empty(t, captureNames(main))

	// both lambdas know the whole group
	assert.Equal(t, []*ir.Sym{evenSym, oddSym}, even.RecSyms())
	assert.Equal(t, []*ir.Sym{evenSym, oddSym}, odd.RecSyms())
}

func TestAnalyze_LetRecAnd_ForwardCallIsTyped(t *testing.T) {
	// f's body is analyzed before g's, but g's type is already known from its signature
	funcs := mustAnalyze(t, `fun main () -> int {
	let rec f = fun () -> int { g(1) + 1 }
	and g = fun (n int) -> int { n };
	f()
}`)

	f := funcByLabel(t, funcs, "main.func0")
	call := f.Body().Value().List[0]
	require.Equal(t, ir.OpCall, call.Op)
	assert.True(t, types.Equal(types.Int(), call.Type))
}

func TestAnalyze_LetRecAnd_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"non-function literal", `fun main () -> int { let rec f = fun () -> int { x } and x = 1; return 0; }`},
		{"re-declared within group", `fun main () -> int { let rec f = fun () {} and f = fun () {}; return 0; }`},
		{"re-declared from scope", `fun main () -> int { let g = 1; let rec f = fun () {} and g = fun () {}; return 0; }`},
		{"mismatched annotation", `fun main () -> int { let rec f = fun () {} and g fun () -> int = fun () {}; return 0; }`},
		{"wrong arguments to sibling", `fun main () -> int { let rec f = fun () -> int { g() } and g = fun (n int) -> int { n }; return 0; }`},
		{"assigning a sibling", `fun main () -> int { let rec f = fun () { g = fun () {}; } and g = fun () {}; return 0; }`},
		{"referencing a sibling", `fun main () -> int { let rec f = fun () { let p = &g; } and g = fun () {}; return 0; }`},
		{"used before the group", `fun main () -> int { let h = g; let rec f = fun () {} and g = fun () {}; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Mutated(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		mutated bool
	}{
		{"never written", `let x = 1; return x;`, false},
		{"assigned", `let x = 1; x = 2; return x;`, true},
		{"assign op", `let x = 1; x += 2; return x;`, true},
		{"field assigned", `let x = (1, 2); x.0 = 3; return x.0;`, true},
		{"nested field assigned", `let x = ((1, 2), 3); x.0.1 = 4; return x.1;`, true},
		{"address taken", `let x = 1; let p = &x; return *p;`, true},
		{"field address taken", `let x = (1, 2); let p = &x.1; return *p;`, true},
		{"written through", `let x *int = nil; *x = 1; return 0;`, false},
		{"field written through", `let x *(int, int) = nil; (*x).0 = 1; return 0;`, false},
		{"read by a closure", `let x = 1; let f = fun () -> int { return x; }; return f();`, false},
		{"assigned by a closure", `let x = 1; let f = fun () { x = 2; }; f(); return x;`, true},
		{"let rec binding", `let rec x = fun () -> int { return x(); }; return x();`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, "fun main () -> int { "+tt.body+" }")

			require.NotEmpty(t, funcs)
			require.NotEmpty(t, funcs[0].Body().List)
			decl := funcs[0].Body().List[0]
			if decl.Op == ir.OpRecGroup {
				decl = decl.List[0]
			}
			require.NotNil(t, decl.Sym)
			assert.Equal(t, tt.mutated, decl.Sym.Observed(ir.SOMutated))
		})
	}
}

func TestAnalyze_Mutated_Params(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (x int, y int) -> int { y = 1; return x + y; } fun main () -> int { return f(1, 2); }`)

	require.NotEmpty(t, funcs)
	params := funcs[0].Signature.Params
	require.Len(t, params, 2)
	require.NotNil(t, params[0].Sym)
	require.NotNil(t, params[1].Sym)

	// a parameter is an ordinary variable once it's inside the function
	assert.False(t, params[0].Sym.Observed(ir.SOMutated))
	assert.True(t, params[1].Sym.Observed(ir.SOMutated))
}

func TestAnalyze_UntypedArithmetic(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = 1 + 2 * 3; return x; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	decl := main.Body().List[0]
	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Int(), decl.Sym.Type))

	// materializing the declaration pushes the default all the way down to the literals
	e := decl.List[2]
	assert.True(t, types.Equal(types.Int(), e.Type))
	assert.True(t, types.Equal(types.Int(), e.List[0].Type))
	assert.True(t, types.Equal(types.Int(), e.List[1].Type))
	assert.True(t, types.Equal(types.Int(), e.List[1].List[0].Type))
}

func TestAnalyze_UntypedArithmetic_Tuple(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = (1 + 2, 3); return x.0; }`)

	require.Len(t, funcs, 1)
	decl := funcs[0].Body().List[0]

	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Tuple([]*types.Type{types.Int(), types.Int()}), decl.Sym.Type))
}

func TestAnalyze_Negation_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"bool", `fun main () -> int { let b = -true; return 0; }`},
		{"bool annotation", `fun main () -> int { let b bool = -true; return 0; }`},
		{"pointer", `fun main () -> int { let x = 1; let p = -&x; return 0; }`},
		{"tuple", `fun main () -> int { let t = -(1, 2); return 0; }`},
		{"returned as int", `fun main () -> int { return -true; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Bool(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a = true; let b bool = false; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 3)
	for _, decl := range main.Body().List[:2] {
		require.NotNil(t, decl.Sym)
		assert.True(t, types.Equal(types.Bool(), decl.Sym.Type))
		assert.True(t, types.Equal(types.Bool(), decl.List[2].Type))
	}
}

func TestAnalyze_Bool_Param(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (b bool) -> bool { return !b; } fun main () -> int { let b = f(true); return 0; }`)

	require.Len(t, funcs, 2)
	assert.True(t, types.Equal(types.Function([]*types.Type{types.Bool()}, types.Bool()), funcs[0].Type))

	decl := funcs[1].Body().List[0]
	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Bool(), decl.Sym.Type))
}

func TestAnalyze_Not(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a = true; let b = !!a; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 3)
	e := main.Body().List[1].List[2]
	require.Equal(t, ir.OpNot, e.Op)
	assert.True(t, types.Equal(types.Bool(), e.Type))

	require.Len(t, e.List, 1)
	assert.True(t, types.Equal(types.Bool(), e.List[0].Type))
}

func TestAnalyze_Logical(t *testing.T) {
	tests := []struct {
		name string
		op   ir.Op
		test string
	}{
		{"and", ir.OpAnd, `fun main () -> int { let a = true; let b = a && false; return 0; }`},
		{"or", ir.OpOr, `fun main () -> int { let a = true; let b = a || false; return 0; }`},
		{"nested", ir.OpOr, `fun main () -> int { let a = true; let b = a && false || !a; return 0; }`},
		{"comparison operands", ir.OpAnd, `fun main () -> int { let x = 1; let b = x < 2 && x != 0; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, tt.test)

			require.Len(t, funcs, 1)
			main := funcs[0]

			require.Len(t, main.Body().List, 3)
			e := main.Body().List[1].List[2]
			require.Equal(t, tt.op, e.Op)
			assert.True(t, types.Equal(types.Bool(), e.Type))

			require.Len(t, e.List, 2)
			assert.True(t, types.Equal(types.Bool(), e.List[0].Type))
			assert.True(t, types.Equal(types.Bool(), e.List[1].Type))
		})
	}
}

func TestAnalyze_Logical_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"untyped int operands", `fun main () -> int { let b = 1 && 2; return 0; }`},
		{"int left", `fun main () -> int { let x = 1; let b = x && true; return 0; }`},
		{"int right", `fun main () -> int { let x = 1; let b = true || x; return 0; }`},
		{"nil operand", `fun main () -> int { let b = nil && true; return 0; }`},
		{"pointer operand", `fun main () -> int { let x = true; let b = &x || true; return 0; }`},
		{"result into int", `fun main () -> int { let x int = true && false; return x; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Comparison(t *testing.T) {
	tests := []struct {
		name string
		op   ir.Op
		test string
	}{
		{"equal", ir.OpEqual, `fun main () -> int { let x = 1; let b = x == 2; return 0; }`},
		{"not equal", ir.OpNotEqual, `fun main () -> int { let x = 1; let b = x != 2; return 0; }`},
		{"less", ir.OpLess, `fun main () -> int { let x = 1; let b = x < 2; return 0; }`},
		{"less equal", ir.OpLessEqual, `fun main () -> int { let x = 1; let b = x <= 2; return 0; }`},
		{"greater", ir.OpGreater, `fun main () -> int { let x = 1; let b = x > 2; return 0; }`},
		{"greater equal", ir.OpGreaterEqual, `fun main () -> int { let x = 1; let b = x >= 2; return 0; }`},
		{"untyped on left", ir.OpLess, `fun main () -> int { let x = 1; let b = 2 < x; return 0; }`},
		{"both untyped", ir.OpLess, `fun main () -> int { let x = 1; let b = 1 < 2; return 0; }`},
		{"untyped arithmetic", ir.OpEqual, `fun main () -> int { let x = 1; let b = 1 + 2 == 3; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, tt.test)

			require.Len(t, funcs, 1)
			main := funcs[0]

			require.Len(t, main.Body().List, 3)
			e := main.Body().List[1].List[2]
			require.Equal(t, tt.op, e.Op)
			assert.True(t, types.Equal(types.Bool(), e.Type))

			// operands always settle on a concrete type, even when neither side has one
			require.Len(t, e.List, 2)
			assert.True(t, types.Equal(types.Int(), e.List[0].Type))
			assert.True(t, types.Equal(types.Int(), e.List[1].Type))
		})
	}
}

func TestAnalyze_Comparison_Equality(t *testing.T) {
	tests := []struct {
		name    string
		operand *types.Type
		test    string
	}{
		{"bool", types.Bool(), `fun main () -> int { let a = true; let b = a == false; return 0; }`},
		{"pointer", types.Pointer(types.Int()), `fun main () -> int { let x = 1; let b = &x != &x; return 0; }`},
		{"pointer and nil", types.Pointer(types.Int()), `fun main () -> int { let p *int = nil; let b = p == nil; return 0; }`},
		{"nil and pointer", types.Pointer(types.Int()), `fun main () -> int { let p *int = nil; let b = nil != p; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, tt.test)

			require.Len(t, funcs, 1)
			main := funcs[0]

			require.Len(t, main.Body().List, 3)
			e := main.Body().List[1].List[2]
			assert.True(t, types.Equal(types.Bool(), e.Type))

			// a nil operand takes its pointer type from the other side
			require.Len(t, e.List, 2)
			assert.True(t, types.Equal(tt.operand, e.List[0].Type))
			assert.True(t, types.Equal(tt.operand, e.List[1].Type))
		})
	}
}

func TestAnalyze_Comparison_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"int and bool", `fun main () -> int { let x = 1; let b = x == true; return 0; }`},
		{"untyped int and bool", `fun main () -> int { let b = 1 == true; return 0; }`},
		{"int and pointer", `fun main () -> int { let x = 1; let b = &x == 1; return 0; }`},
		{"mismatched pointers", `fun main () -> int { let x = 1; let y = true; let b = &x == &y; return 0; }`},
		{"nil and nil", `fun main () -> int { let b = nil == nil; return 0; }`},
		{"nil and untyped int", `fun main () -> int { let b = nil == 1; return 0; }`},
		{"nil and int", `fun main () -> int { let x = 1; let b = x != nil; return 0; }`},
		{"overflowing literal", `fun main () -> int { let x = 1; let b = x < 9_223_372_036_854_775_808; return 0; }`},
		{"ordered bools", `fun main () -> int { let b = true < false; return 0; }`},
		{"ordered pointers", `fun main () -> int { let x = 1; let b = &x <= &x; return 0; }`},
		{"functions", `fun f () {} fun main () -> int { let b = f == f; return 0; }`},
		{"function and nil", `fun f () {} fun main () -> int { let b = f == nil; return 0; }`},
		{"tuples", `fun main () -> int { let t = (1, 2); let b = t == t; return 0; }`},
		{"units", `fun main () -> int { let b = () == (); return 0; }`},
		{"result into int", `fun main () -> int { let x int = 1 == 1; return x; }`},
		{"returned as int", `fun main () -> int { return 1 < 2; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Bool_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"not on untyped int", `fun main () -> int { let b = !1; return 0; }`},
		{"not on int", `fun main () -> int { let x = 1; let b = !x; return 0; }`},
		{"not on nil", `fun main () -> int { let b = !nil; return 0; }`},
		{"int annotation", `fun main () -> int { let x int = true; return x; }`},
		{"bool annotation on int", `fun main () -> int { let b bool = 1; return 0; }`},
		{"bool annotation on arithmetic", `fun main () -> int { let b bool = 1 + 2; return 0; }`},
		{"nil into bool", `fun main () -> int { let b bool = nil; return 0; }`},
		{"arithmetic", `fun main () -> int { let b = true + false; return 0; }`},
		{"arithmetic with int", `fun main () -> int { let b = true * 2; return 0; }`},
		{"assignment op", `fun main () -> int { let b = true; b += false; return 0; }`},
		{"returned as int", `fun main () -> int { return true; }`},
		{"bool argument for int", `fun f (x int) -> int { return x; } fun main () -> int { return f(true); }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Conditional(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = if true { 1 } else { 2 }; x }`)

	cond := funcs[0].Body().Stmts()[0].List[2]
	require.Equal(t, ir.OpConditional, cond.Op)
	assert.True(t, types.Equal(types.Bool(), cond.List[0].Type))

	// the untyped branches are materialized along with the conditional
	assert.True(t, types.Equal(types.Int(), cond.Type))
	assert.True(t, types.Equal(types.Int(), cond.List[1].Value().Type))
	assert.True(t, types.Equal(types.Int(), cond.List[2].Value().Type))
}

func TestAnalyze_Conditional_SettlesBranches(t *testing.T) {
	tests := []struct {
		name string
		test string
		want *types.Type
	}{
		{"untyped against concrete sibling", `fun main () -> int { let y = 5; let x = if true { 1 } else { y }; 0 }`, types.Int()},
		{"nil against pointer sibling", `fun main () -> int { let y = 5; let x = if true { nil } else { &y }; 0 }`, types.Pointer(types.Int())},
		{"nil against annotation", `fun main () -> int { let y = 5; let x *int = if true { nil } else { &y }; 0 }`, types.Pointer(types.Int())},
		{"tuple against annotation", `fun main () -> int { let x (int, int) = if true { (1, 2) } else { (3, 4) }; 0 }`, types.Tuple([]*types.Type{types.Int(), types.Int()})},
		{"diverging branch", `fun main () -> int { let x = if true { 1 } else { return 0; }; 0 }`, types.Int()},
		{"diverging consequent", `fun main () -> int { let x = if true { return 0; } else { 1 }; 0 }`, types.Int()},
		{"diverging consequent against pointer", `fun main () -> int { let y = 5; let x = if true { return 0; } else { &y }; 0 }`, types.Pointer(types.Int())},
		{"diverging elif consequent", `fun main () -> int { let x = if true { 1 } elif false { return 0; } else { 2 }; 0 }`, types.Int()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, tt.test)

			stmts := funcs[0].Body().Stmts()
			cond := stmts[len(stmts)-1].List[2]
			require.Equal(t, ir.OpConditional, cond.Op)
			assert.True(t, types.Equal(tt.want, cond.Type), "got %v", cond.Type)
		})
	}
}

func TestAnalyze_Conditional_DivergingConsequentAsTrailingValue(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (n int) -> int { if n < 0 { return 1; } else { 3 } } fun main () -> int { f(1) }`)

	cond := funcs[0].Body().Value()
	require.Equal(t, ir.OpConditional, cond.Op)
	assert.True(t, types.Equal(types.Int(), cond.Type), "got %v", cond.Type)

	// the live branch's untyped value settles along with the conditional
	assert.True(t, types.Equal(types.Int(), cond.List[2].Value().Type), "got %v", cond.List[2].Value().Type)
}

func TestAnalyze_Conditional_Elif(t *testing.T) {
	funcs := mustAnalyze(t, `fun f (n int) -> int { if n < 0 { 0 } elif n == 0 { 1 } else { 2 } } fun main () -> int { f(1) }`)

	cond := funcs[0].Body().Value()
	require.Equal(t, ir.OpConditional, cond.Op)
	assert.True(t, types.Equal(types.Int(), cond.Type))

	// the elif chains on as the alternative
	elif := cond.List[2]
	require.Equal(t, ir.OpConditional, elif.Op)
	assert.True(t, types.Equal(types.Int(), elif.Type))
}

func TestAnalyze_Conditional_Unit(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"no alternative as statement", `fun main () -> int { let x = 1; if x > 0 { x = 2; }; x }`},
		{"no alternative as trailing value", `fun f (p *int) { if *p > 0 { *p = 0; } } fun main () -> int { 0 }`},
		{"unit call as consequent value", `fun g () { } fun main () -> int { if true { g() }; 0 }`},
		{"both branches unit", `fun g () { } fun main () -> int { if true { g(); } else { }; 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustAnalyze(t, tt.test)
		})
	}
}

func TestAnalyze_Conditional_Statement(t *testing.T) {
	// a discarded value is still materialized
	funcs := mustAnalyze(t, `fun main () -> int { if true { 1 } else { 2 }; 0 }`)

	cond := funcs[0].Body().Stmts()[0]
	require.Equal(t, ir.OpConditional, cond.Op)
	assert.True(t, types.Equal(types.Int(), cond.Type))
}

func TestAnalyze_Conditional_Diverges(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"as trailing value", `fun f (b bool) -> int { if b { return 1; } else { return 2; } } fun main () -> int { 0 }`},
		{"as last statement", `fun f (b bool) -> int { if b { return 1; } else { return 2; }; } fun main () -> int { 0 }`},
		{"through elif", `fun f (n int) -> int { if n < 0 { return 0; } elif n == 0 { return 1; } else { return 2; }; } fun main () -> int { 0 }`},
		{"nested in branch", `fun f (a bool, b bool) -> int { if a { if b { return 1; } else { return 2; } } else { 3 } } fun main () -> int { 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustAnalyze(t, tt.test)
		})
	}
}

func TestAnalyze_Conditional_Scope(t *testing.T) {
	// a branch can shadow an outer variable without disturbing it
	funcs := mustAnalyze(t, `fun main () -> int { let x = 1; if true { let x = false; }; x }`)

	body := funcs[0].Body()
	outer := body.Stmts()[0].Sym
	inner := body.Stmts()[1].List[1].Stmts()[0].Sym
	assert.NotSame(t, outer, inner)
	assert.Same(t, outer, body.Value().Sym)
}

func TestAnalyze_Conditional_LambdaDeclaredOnce(t *testing.T) {
	// materializing the untyped conditional must not analyze the branch's lambda a second time
	funcs := mustAnalyze(t, `fun main () -> int { let x = if true { let g = fun () -> int { 1 }; 1 } else { 2 }; x }`)

	require.Len(t, funcs, 2)
	funcByLabel(t, funcs, "main.func0")
}

func TestAnalyze_Conditional_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"int condition", `fun main () -> int { if 1 { 1 } else { 2 } }`},
		{"pointer condition", `fun main () -> int { let x = 1; if &x { 1 } else { 2 } }`},
		{"mismatched branches", `fun main () -> int { let x = if true { 1 } else { true }; 0 }`},
		{"value against unit branch", `fun main () -> int { let x = if true { 1 } else { }; 0 }`},
		{"mismatched elif", `fun main () -> int { let x = if true { 1 } elif false { true } else { 2 }; 0 }`},
		{"value without alternative", `fun main () -> int { if true { 1 }; 0 }`},
		{"annotation mismatch", `fun main () -> int { let x bool = if true { 1 } else { 2 }; 0 }`},
		{"nil in both branches", `fun main () -> int { let p = if true { nil } else { nil }; 0 }`},
		{"wrong result type", `fun main () -> int { if true { true } else { false } }`},
		{"branch local out of scope", `fun main () -> int { if true { let x = 1; }; x }`},
		{"undeclared in condition", `fun main () -> int { if y { 1 } else { 2 } }`},
		{"error inside branch", `fun main () -> int { if true { let x int = true; }; 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Conditional_MissingReturn(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"no alternative", `fun f (b bool) -> int { if b { return 1; }; } fun main () -> int { 0 }`},
		{"one branch falls through", `fun f (b bool) -> int { let x = 1; if b { return 1; } else { x = 2; }; } fun main () -> int { 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "missing return")
		})
	}
}

func TestAnalyze_Loop(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = loop { break 1; }; x }`)

	loop := funcs[0].Body().Stmts()[0].List[2]
	require.Equal(t, ir.OpLoop, loop.Op)

	// the untyped break value is materialized along with the loop
	assert.True(t, types.Equal(types.Int(), loop.Type))
	assert.True(t, types.Equal(types.Int(), loop.Body().Stmts()[0].List[0].Type))
}

func TestAnalyze_Loop_SettlesBreaks(t *testing.T) {
	tests := []struct {
		name string
		test string
		want *types.Type
	}{
		{"bare break", `fun main () -> int { let x = loop { break; }; 0 }`, types.Unit()},
		{"untyped against concrete sibling", `fun main () -> int { let y = 5; let x = loop { if true { break 1; }; break y; }; 0 }`, types.Int()},
		{"nil against pointer sibling", `fun main () -> int { let y = 5; let x = loop { if true { break nil; }; break &y; }; 0 }`, types.Pointer(types.Int())},
		{"nil against annotation", `fun main () -> int { let x *int = loop { break nil; }; 0 }`, types.Pointer(types.Int())},
		{"tuple against annotation", `fun main () -> int { let x (int, int) = loop { break (1, 2); }; 0 }`, types.Tuple([]*types.Type{types.Int(), types.Int()})},
		{"break nested in conditional", `fun main () -> int { let x = loop { if true { break 1; } else { break 2; }; }; 0 }`, types.Int()},
		{"inner break skips outer loop", `fun main () -> int { let x = loop { loop { break true; }; break 1; }; 0 }`, types.Int()},
		{"no break against annotation", `fun main () -> int { let x int = loop { return 0; }; 0 }`, types.Int()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, tt.test)

			stmts := funcs[0].Body().Stmts()
			loop := stmts[len(stmts)-1].List[2]
			require.Equal(t, ir.OpLoop, loop.Op)
			assert.True(t, types.Equal(tt.want, loop.Type), "got %v", loop.Type)
		})
	}
}

func TestAnalyze_Loop_AsTrailingValue(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { loop { break 3; } }`)

	loop := funcs[0].Body().Value()
	require.Equal(t, ir.OpLoop, loop.Op)
	assert.True(t, types.Equal(types.Int(), loop.Type), "got %v", loop.Type)
}

func TestAnalyze_Loop_Statement(t *testing.T) {
	// a discarded value is still materialized
	funcs := mustAnalyze(t, `fun main () -> int { loop { break 1; }; 0 }`)

	loop := funcs[0].Body().Stmts()[0]
	require.Equal(t, ir.OpLoop, loop.Op)
	assert.True(t, types.Equal(types.Int(), loop.Type))
}

func TestAnalyze_Loop_Comparison(t *testing.T) {
	// the untyped loop settles against its concrete sibling
	funcs := mustAnalyze(t, `fun main () -> int { let y = 1; let b = loop { break 1; } == y; 0 }`)

	cmp := funcs[0].Body().Stmts()[1].List[2]
	require.Equal(t, ir.OpEqual, cmp.Op)
	assert.True(t, types.Equal(types.Int(), cmp.List[0].Type))
}

func TestAnalyze_Loop_LambdaDeclaredOnce(t *testing.T) {
	// materializing the untyped loop must not analyze the body's lambda a second time
	funcs := mustAnalyze(t, `fun main () -> int { let x = loop { let g = fun () -> int { 1 }; break 1; }; x }`)

	require.Len(t, funcs, 2)
	funcByLabel(t, funcs, "main.func0")
}

func TestAnalyze_Loop_Valid(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"continue", `fun main () -> int { let i = 0; loop { i = i + 1; if i < 3 { continue; }; break; }; i }`},
		{"continue in nested loop", `fun main () -> int { loop { loop { continue; }; }; }`},
		{"diverging branch beside value", `fun main () -> int { let i = 0; loop { let x = if i > 3 { break; } else { 5 }; i = i + x; }; i }`},
		{"break in loop inside lambda", `fun main () -> int { let f = fun () -> int { loop { break 1; } }; f() }`},
		{"unit trailing value in body", `fun g () { } fun main () -> int { loop { g() }; }`},
		{"break leaves a loop that falls through", `fun main () -> int { loop { break; }; 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustAnalyze(t, tt.test)
		})
	}
}

func TestAnalyze_Loop_Diverges(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"as trailing value", `fun f () -> int { loop { return 1; } } fun main () -> int { 0 }`},
		{"as last statement", `fun f () -> int { loop { return 1; }; } fun main () -> int { 0 }`},
		{"break only from inner loop", `fun f () -> int { loop { loop { break; }; return 1; }; } fun main () -> int { 0 }`},
		{"empty body", `fun f () -> int { loop { }; } fun main () -> int { 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustAnalyze(t, tt.test)
		})
	}
}

func TestAnalyze_Loop_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"mismatched breaks", `fun main () -> int { let x = loop { if true { break 1; }; break true; }; 0 }`},
		{"value against bare break", `fun main () -> int { let x = loop { if true { break 1; }; break; }; 0 }`},
		{"annotation mismatch", `fun main () -> int { let x bool = loop { break 1; }; 0 }`},
		{"nil in every break", `fun main () -> int { let p = loop { break nil; }; 0 }`},
		{"wrong result type", `fun main () -> int { loop { break true; } }`},
		{"non-unit trailing value in body", `fun main () -> int { loop { 5 }; }`},
		{"error inside break value", `fun main () -> int { loop { break y; }; }`},
		{"unreachable after break", `fun main () -> int { loop { break; let x = 1; }; 0 }`},
		{"unreachable after continue", `fun main () -> int { loop { continue; let x = 1; }; }`},
		{"unreachable after diverging loop", `fun main () -> int { loop { }; 0 }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_Loop_Placement_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
		msg  string
	}{
		{"break outside loop", `fun main () -> int { break; }`, "break statement appears outside of a loop"},
		{"break in conditional outside loop", `fun main () -> int { if true { break; }; 0 }`, "break statement appears outside of a loop"},
		{"break in lambda outside loop", `fun main () -> int { let f = fun () { break; }; 0 }`, "break statement appears outside of a loop"},
		{"break in lambda inside loop", `fun main () -> int { loop { let f = fun () { break; }; }; }`, "break inside a closure cannot exit an enclosing loop"},
		{"break in lambda nested in conditional inside loop", `fun main () -> int { loop { if true { let f = fun () { break; }; }; }; }`, "break inside a closure cannot exit an enclosing loop"},
		{"continue outside loop", `fun main () -> int { continue; }`, "continue statement appears outside of a loop"},
		{"continue in lambda inside loop", `fun main () -> int { loop { let f = fun () { continue; }; }; }`, "continue inside a closure cannot exit an enclosing loop"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.msg)
		})
	}
}

func TestAnalyze_Loop_MissingReturn(t *testing.T) {
	_, err := analyzeSrc(t, `fun f () -> int { loop { break; }; } fun main () -> int { 0 }`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing return")
}

// mustAnalyze parses and analyzes src, returning every function in the program, lifted lambdas included.
// TestAnalyze_IntLiteralRangeFollowsIntSize covers int literals being checked against the width of int on the target
func TestAnalyze_IntLiteralRangeFollowsIntSize(t *testing.T) {
	src := `fun main () -> int { 3_000_000_000 }`

	t.Run("wide int", func(t *testing.T) {
		withIntSize(t, 8)

		_, err := analyzeSrc(t, src)
		assert.NoError(t, err)
	})

	t.Run("narrow int", func(t *testing.T) {
		withIntSize(t, 4)

		_, err := analyzeSrc(t, src)
		assert.Error(t, err)
	})
}

// TestAnalyze_UintLiteralRangeFollowsIntSize covers uint literals being checked against the width of int on the target
func TestAnalyze_UintLiteralRangeFollowsIntSize(t *testing.T) {
	src := `fun main () -> uint { 4_294_967_296 }`

	t.Run("wide int", func(t *testing.T) {
		withIntSize(t, 8)

		_, err := analyzeSrc(t, src)
		assert.NoError(t, err)
	})

	t.Run("narrow int", func(t *testing.T) {
		withIntSize(t, 4)

		_, err := analyzeSrc(t, src)
		assert.Error(t, err)
	})
}

func TestAnalyze_BitwiseBop_SettlesUntypedOperand(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a uint8 = 1; let b = a & 0xF; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 3)
	decl := main.Body().List[1]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.Equal(t, ir.OpBitAnd, e.Op)
	assert.True(t, types.Equal(types.Uint8(), e.Type))

	require.Len(t, e.List, 2)
	assert.True(t, types.Equal(types.Uint8(), e.List[1].Type))
}

func TestAnalyze_BitNot_Inferred(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a uint16 = 1; let b = ~a; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 3)
	decl := main.Body().List[1]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.Equal(t, ir.OpBitNot, e.Op)
	assert.True(t, types.Equal(types.Uint16(), e.Type))
}

func TestAnalyze_BitNot_ChecksUntypedOperand(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let m uint8 = ~0; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	decl := main.Body().List[0]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.True(t, types.Equal(types.Uint8(), e.Type))

	require.Len(t, e.List, 1)
	assert.True(t, types.Equal(types.Uint8(), e.List[0].Type))
}

func TestAnalyze_Shift_TypedAsShiftedValue(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a int8 = 1; let n uint64 = 2; let b = a << n; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 4)
	decl := main.Body().List[2]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.Equal(t, ir.OpShl, e.Op)
	assert.True(t, types.Equal(types.Int8(), e.Type))

	require.Len(t, e.List, 2)
	assert.True(t, types.Equal(types.Int8(), e.List[0].Type))
	assert.True(t, types.Equal(types.Uint64(), e.List[1].Type))
}

func TestAnalyze_Shift_UntypedCountSettlesOnUint(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let a int = 1; let b = a >> 3; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 3)
	decl := main.Body().List[1]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.Equal(t, ir.OpShr, e.Op)
	assert.True(t, types.Equal(types.Int(), e.Type))

	require.Len(t, e.List, 2)
	assert.True(t, types.Equal(types.Uint(), e.List[1].Type))
}

func TestAnalyze_Shift_UntypedValueTakesContext(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let b uint8 = 1 << 7; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	decl := main.Body().List[0]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.True(t, types.Equal(types.Uint8(), e.Type))

	require.Len(t, e.List, 2)
	assert.True(t, types.Equal(types.Uint8(), e.List[0].Type))
	assert.True(t, types.Equal(types.Uint(), e.List[1].Type))
}

func TestAnalyze_Shift_UntypedValueDefaultsToInt(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let b = 1 << 3; return 0; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	decl := main.Body().List[0]

	require.Len(t, decl.List, 3)
	e := decl.List[2]
	assert.True(t, types.Equal(types.Int(), e.Type))

	require.Len(t, e.List, 2)
	assert.True(t, types.Equal(types.Int(), e.List[0].Type))
	assert.True(t, types.Equal(types.Uint(), e.List[1].Type))
}

func TestAnalyze_Bitwise(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"and assign", `fun main () -> int { let a uint8 = 1; a &= 0xF0; return 0; }`},
		{"or assign", `fun main () -> int { let a int16 = 1; a |= 2; return 0; }`},
		{"xor assign", `fun main () -> int { let a int = 1; a ^= -1; return 0; }`},
		{"shift assign with untyped count", `fun main () -> int { let a uint32 = 1; a <<= 31; return 0; }`},
		{"shift assign with narrower count", `fun main () -> int { let a int64 = 1; let n uint8 = 3; a >>= n; return 0; }`},
		{"count one below width", `fun main () -> uint8 { let a uint8 = 1; a << 7 }`},
		{"constant expression count below width", `fun main () -> uint8 { let a uint8 = 1; a << (3 + 4) }`},
		{"cast count below width", `fun main () -> int { let a int = 1; a << (uint) 63 }`},
		{"count wider than value", `fun main () -> uint8 { let a uint8 = 1; let n uint64 = 300; a >> n }`},
		{"signed shifted value", `fun main () -> int8 { let a int8 = -128; a >> 7 }`},
		{"not of shift", `fun main () -> uint16 { ~(1 << 15) }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.NoError(t, err)
		})
	}
}

func TestAnalyze_Bitwise_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"and on bools", `fun main () -> int { let b = true & false; return 0; }`},
		{"or on mixed widths", `fun main () -> int { let a uint8 = 1; let b uint16 = 2; let c = a | b; return 0; }`},
		{"xor on pointers", `fun main () -> int { let a = 1; let p = &a; let q = p ^ p; return 0; }`},
		{"not on bool", `fun main () -> int { let b = ~true; return 0; }`},
		{"compound assign on mixed types", `fun main () -> int { let a uint8 = 1; let b uint16 = 2; a &= b; return 0; }`},
		{"shift a bool", `fun main () -> int { let b = true << 1; return 0; }`},
		{"signed count", `fun main () -> int { let a int = 1; let n int = 1; a << n }`},
		{"bool count", `fun main () -> int { let a int = 1; a << true }`},
		{"negative literal count", `fun main () -> int { let a int = 1; a << -1 }`},
		{"count equal to width", `fun main () -> uint8 { let a uint8 = 1; a << 8 }`},
		{"count beyond int width", `fun main () -> int { 1 << 64 }`},
		{"count beyond width of context", `fun main () -> int { let a int16 = 1 >> 16; return 0; }`},
		{"shift assign count equal to width", `fun main () -> int { let a uint16 = 1; a <<= 16; return 0; }`},
		{"shift assign signed count", `fun main () -> int { let a int = 1; let n int = 1; a >>= n; return 0; }`},
		{"shift assign to non-integer", `fun main () -> int { let b = true; b <<= 1; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_ShiftCountTooLarge_Message(t *testing.T) {
	_, err := analyzeSrc(t, `fun main () -> uint8 { let a uint8 = 1; a << 8 }`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "shift count 8 is too large for uint8, which is 8 bits wide")
}

// TestAnalyze_ShiftCountLimitFollowsIntSize covers the largest constant count for int following int's width on the target
func TestAnalyze_ShiftCountLimitFollowsIntSize(t *testing.T) {
	src := `fun main () -> int { let a int = 1; a << 40 }`

	t.Run("wide int", func(t *testing.T) {
		withIntSize(t, 8)

		_, err := analyzeSrc(t, src)
		assert.NoError(t, err)
	})

	t.Run("narrow int", func(t *testing.T) {
		withIntSize(t, 4)

		_, err := analyzeSrc(t, src)
		assert.Error(t, err)
	})
}

func TestAnalyze_Cast(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x int32 = 1; return (int) x; }`)

	require.Len(t, funcs, 1)
	main := funcs[0]

	require.Len(t, main.Body().List, 2)
	ret := main.Body().List[1]

	require.Len(t, ret.List, 1)
	cast := ret.List[0]
	assert.Equal(t, ir.OpCast, cast.Op)
	assert.True(t, types.Equal(types.Int(), cast.Type))

	require.Len(t, cast.List, 2)
	assert.True(t, types.Equal(types.Int32(), cast.List[1].Type))
}

func TestAnalyze_Cast_BetweenIntegerTypes(t *testing.T) {
	tests := []struct {
		name string
		from *types.Type
		to   *types.Type
	}{
		{"widen signed", types.Int8(), types.Int64()},
		{"widen unsigned", types.Uint16(), types.Uint32()},
		{"narrow", types.Int(), types.Uint8()},
		{"signed to unsigned", types.Int32(), types.Uint32()},
		{"unsigned to signed", types.Uint64(), types.Int64()},
		{"identity", types.Int16(), types.Int16()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcs := mustAnalyze(t, fmt.Sprintf(`fun f (x %v) -> %v { return (%v) x; }`, tt.from, tt.to, tt.to))

			require.Len(t, funcs, 1)
			f := funcs[0]

			require.Len(t, f.Body().List, 1)
			ret := f.Body().List[0]

			require.Len(t, ret.List, 1)
			cast := ret.List[0]
			assert.True(t, types.Equal(tt.to, cast.Type), "want %v, got %v", tt.to, cast.Type)

			require.Len(t, cast.List, 2)
			assert.True(t, types.Equal(tt.from, cast.List[1].Type), "want %v, got %v", tt.from, cast.List[1].Type)
		})
	}
}

func TestAnalyze_Cast_ConstantTakesTarget(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = (uint8) 255; return 0; }`)

	require.Len(t, funcs, 1)
	decl := funcs[0].Body().List[0]

	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Uint8(), decl.Sym.Type))

	cast := decl.List[2]
	require.Len(t, cast.List, 2)
	assert.True(t, types.Equal(types.Uint8(), cast.List[1].Type))
}

func TestAnalyze_Cast_ConstantExpressionTakesTarget(t *testing.T) {
	funcs := mustAnalyze(t, `fun main () -> int { let x = (int8) (1 + 2); return 0; }`)

	require.Len(t, funcs, 1)
	decl := funcs[0].Body().List[0]

	cast := decl.List[2]
	require.Len(t, cast.List, 2)
	sum := cast.List[1]
	assert.True(t, types.Equal(types.Int8(), sum.Type))

	require.Len(t, sum.List, 2)
	assert.True(t, types.Equal(types.Int8(), sum.List[0].Type))
	assert.True(t, types.Equal(types.Int8(), sum.List[1].Type))
}

func TestAnalyze_Cast_TypedOperandKeepsItsType(t *testing.T) {
	// an operand with a type of its own isn't pushed toward the target, so x + 1 stays an int
	funcs := mustAnalyze(t, `fun main () -> int { let x = 1; let y = (uint8) (x + 1); return 0; }`)

	require.Len(t, funcs, 1)
	decl := funcs[0].Body().List[1]

	require.NotNil(t, decl.Sym)
	assert.True(t, types.Equal(types.Uint8(), decl.Sym.Type))

	cast := decl.List[2]
	require.Len(t, cast.List, 2)
	assert.True(t, types.Equal(types.Int(), cast.List[1].Type))
}

func TestAnalyze_Cast_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"to bool", `fun main () -> int { let x = 1; let b = (bool) x; return 0; }`},
		{"to pointer", `fun main () -> int { let x = 1; let p = (*int) x; return 0; }`},
		{"to tuple", `fun main () -> int { let x = 1; let t = ((int, int)) x; return 0; }`},
		{"to function", `fun main () -> int { let x = 1; let f = (fun () -> int) x; return 0; }`},
		{"to unit", `fun main () -> int { let x = 1; let u = (()) x; return 0; }`},
		{"from bool", `fun main () -> int { return (int) true; }`},
		{"from pointer", `fun main () -> int { let x = 1; return (int) &x; }`},
		{"from nil", `fun main () -> int { return (int) nil; }`},
		{"from tuple", `fun main () -> int { return (int) (1, 2); }`},
		{"from unit", `fun main () -> int { return (int) (); }`},
		{"from function", `fun f () {} fun main () -> int { return (int) f; }`},
		{"undeclared operand", `fun main () -> int { return (int) x; }`},
		{"constant overflows target", `fun main () -> int { let x = (uint8) 256; return 0; }`},
		{"constant underflows target", `fun main () -> int { let x = (int8) -129; return 0; }`},
		{"negative constant to unsigned", `fun main () -> int { let x = (uint8) -1; return 0; }`},
		{"result into other type", `fun main () -> int { let x = 1; let y int32 = (uint8) x; return 0; }`},
		{"result returned as other type", `fun main () -> int { let x int8 = 1; return (int32) x; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

func TestAnalyze_NegatedLiteral_SignedMinimum(t *testing.T) {
	tests := []struct {
		name string
		typ  *types.Type
		min  string
	}{
		{"int8", types.Int8(), "-128"},
		{"int16", types.Int16(), "-32_768"},
		{"int32", types.Int32(), "-2_147_483_648"},
		{"int64", types.Int64(), "-9_223_372_036_854_775_808"},
		{"int", types.Int(), "-9_223_372_036_854_775_808"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withIntSize(t, 8)

			funcs := mustAnalyze(t, fmt.Sprintf(`fun main () -> int { let x %v = %s; return 0; }`, tt.typ, tt.min))

			require.Len(t, funcs, 1)
			decl := funcs[0].Body().List[0]

			neg := decl.List[2]
			assert.Equal(t, ir.OpNegate, neg.Op)
			assert.True(t, types.Equal(tt.typ, neg.Type), "want %v, got %v", tt.typ, neg.Type)

			require.Len(t, neg.List, 1)
			assert.True(t, types.Equal(tt.typ, neg.List[0].Type), "want %v, got %v", tt.typ, neg.List[0].Type)
		})
	}
}

func TestAnalyze_NegatedLiteral_SignedMinimumInContext(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"inferred int", `fun main () -> int { let x = -9_223_372_036_854_775_808; return 0; }`},
		{"comparison", `fun main () -> int { let x int8 = 0; let b = x > -128; return 0; }`},
		{"call argument", `fun f (x int16) {} fun main () -> int { f(-32_768); return 0; }`},
		{"return value", `fun f () -> int32 { return -2_147_483_648; } fun main () -> int { return 0; }`},
		{"cast operand", `fun main () -> int { let x = (int8) -128; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withIntSize(t, 8)

			_, err := analyzeSrc(t, tt.test)
			assert.NoError(t, err)
		})
	}
}

func TestAnalyze_NegatedLiteral_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"below int8", `fun main () -> int { let x int8 = -129; return 0; }`},
		{"below int64", `fun main () -> int { let x int64 = -9_223_372_036_854_775_809; return 0; }`},
		{"positive minimum magnitude", `fun main () -> int { let x int8 = 128; return 0; }`},
		{"negative zero for unsigned", `fun main () -> int { let x uint8 = -0; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withIntSize(t, 8)

			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

// withIntSize sets types.IntSize for the rest of the test
func withIntSize(t *testing.T, size int) {
	t.Helper()

	old := types.IntSize
	t.Cleanup(func() { types.IntSize = old })
	types.IntSize = size
}

func mustAnalyze(t *testing.T, src string) []*ir.Node {
	t.Helper()

	funcs, err := analyzeSrc(t, src)
	require.NoError(t, err)

	return funcs
}

// analyzeSrc parses src and runs analysis over it, handing back whatever the analyzer produced.
func analyzeSrc(t *testing.T, src string) ([]*ir.Node, error) {
	t.Helper()

	return Analyze(mustParse(t, src))
}

// funcByLabel finds the lifted function carrying the given label.
func funcByLabel(t *testing.T, funcs []*ir.Node, label string) *ir.Node {
	t.Helper()

	for _, f := range funcs {
		if f.Signature != nil && f.Signature.Label == label {
			return f
		}
	}

	require.FailNowf(t, "no function with label", "label: %s", label)

	return nil
}

func mustParse(t *testing.T, inputStr string) []*ir.Node {
	t.Helper()

	tokens, err := lexer.Tokenize(strings.NewReader(inputStr))
	require.NoError(t, err)

	funcs, err := parser.ParseProgram(tokens)
	require.NoError(t, err)

	return funcs
}

// captureNames drains a function's capture set into sorted names, since map order is unspecified.
func captureNames(fun *ir.Node) []string {
	var names []string
	for _, sym := range fun.Captures() {
		names = append(names, sym.Name)
	}

	return names
}

func TestAnalyze_IntegerWidths_Err(t *testing.T) {
	tests := []struct {
		name string
		test string
	}{
		{"main returns bool", `fun main () -> bool { return true; }`},
		{"mixed signedness", `fun main () -> int { let a int8 = 1; let b uint8 = 2; let c = a + b; return 0; }`},
		{"mixed widths", `fun main () -> int { let a int8 = 1; let b uint16 = 2; let c = a * b; return 0; }`},
		{"int and int32", `fun main () -> int { let a int = 1; let b int32 = 2; let c = a + b; return 0; }`},
		{"int and int64", `fun main () -> int { let a int = 1; let b int64 = 2; let c = a - b; return 0; }`},
		{"mixed compound assignment", `fun main () -> int { let a uint32 = 1; let b uint64 = 2; a += b; return 0; }`},
		{"mixed comparison", `fun main () -> int { let a int16 = 1; let b uint16 = 2; let c = a < b; return 0; }`},
		{"mixed assignment", `fun main () -> int { let a int8 = 1; let b int16 = 2; a = b; return 0; }`},
		{"mixed call argument", `fun f (x uint8) -> uint8 { x } fun main () -> int { let a int8 = 1; f(a); return 0; }`},
		{"negate unsigned", `fun main () -> int { let a uint8 = 1; let b = -a; return 0; }`},
		{"negative literal for unsigned", `fun main () -> int { let a uint8 = -1; return 0; }`},
		{"uint and uint64", `fun main () -> int { let a uint = 1; let b uint64 = 2; let c = a + b; return 0; }`},
		{"int and uint", `fun main () -> int { let a int = 1; let b uint = 2; let c = a + b; return 0; }`},
		{"negate uint", `fun main () -> int { let a uint = 1; let b = -a; return 0; }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := analyzeSrc(t, tt.test)
			assert.Error(t, err)
		})
	}
}

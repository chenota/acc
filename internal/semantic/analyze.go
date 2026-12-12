package semantic

import (
	"fmt"
	"math/big"
	"slices"

	"github.com/chenota/acc/internal/diagnostic"
	"github.com/chenota/acc/internal/ir"
	"github.com/chenota/acc/internal/types"
)

func Analyze(globalFuncs []*ir.Node) ([]*ir.Node, error) {
	globalScope := ir.NewTable()
	a := &analyzer{loops: make(map[*ir.Node]*loopInfo)}

	// register every global function's signature first
	for _, f := range globalFuncs {
		if err := a.registerGlobalFunction(globalScope, f); err != nil {
			return nil, err
		}
	}

	for _, f := range globalFuncs {
		if err := a.analyzeFunctionBody(globalScope, f); err != nil {
			return nil, err
		}
	}

	return slices.Concat(globalFuncs, a.lambdas), nil
}

type analyzer struct {
	lambdas []*ir.Node
	loops   map[*ir.Node]*loopInfo
}

// loopInfo is what an analyzed loop's breaks need from it, and what it needs from its breaks
type loopInfo struct {
	want   *types.Type
	breaks []*ir.Node
}

func (a *analyzer) analyzeStmt(scope *ir.Table, n *ir.Node) error {
	switch n.Op {
	case ir.OpReturn:
		return a.analyzeReturn(scope, n)
	case ir.OpDeclaration:
		return a.analyzeDeclaration(scope, n)
	case ir.OpRecGroup:
		return a.analyzeRecGroup(scope, n)
	case ir.OpAssignment:
		return a.analyzeAssignment(scope, n)
	case ir.OpPlusEq, ir.OpMinusEq, ir.OpDivEq, ir.OpTimesEq, ir.OpBitAndEq, ir.OpBitOrEq, ir.OpBitXorEq:
		return a.analyzeAssignOp(scope, n)
	case ir.OpShlEq, ir.OpShrEq:
		return a.analyzeShiftAssign(scope, n)
	case ir.OpCall:
		return a.inferCall(scope, n)
	case ir.OpConditional:
		if err := a.inferConditional(scope, n); err != nil {
			return err
		}
		// the value is discarded, but it still needs a concrete type
		return a.materialize(scope, n)
	case ir.OpLoop:
		if err := a.inferLoop(scope, n); err != nil {
			return err
		}
		// the value is discarded, but it still needs a concrete type
		return a.materialize(scope, n)
	case ir.OpBreak:
		return a.analyzeBreak(scope, n)
	case ir.OpContinue:
		return a.analyzeContinue(n)
	default:
		return diagnostic.NewError(n.Pos, "unknown statement operation: %d", n.Op)
	}
}

func (a *analyzer) analyzeAssignment(scope *ir.Table, n *ir.Node) error {
	target, e, err := a.analyzeAssignTarget(scope, n)
	if err != nil {
		return err
	}

	// the target's type is what the context expects of the right-hand side
	if err := a.checkExpr(scope, e, target.Type); err != nil {
		return err
	}

	if !types.Equal(target.Type, e.Type) {
		return diagnostic.NewError(n.Pos, "variable assignment with mismatched types: want %v, got %v", target.Type, e.Type)
	}

	return nil
}

func (a *analyzer) analyzeAssignOp(scope *ir.Table, n *ir.Node) error {
	if err := a.analyzeAssignment(scope, n); err != nil {
		return err
	}

	// the target carries the type both operands settled on
	target := n.List[0]
	if !target.Type.IsConcreteNumeric() {
		return diagnostic.NewError(n.Pos, "binary operation unavailable for type: %v", target.Type)
	}

	return nil
}

func (a *analyzer) analyzeShiftAssign(scope *ir.Table, n *ir.Node) error {
	target, count, err := a.analyzeAssignTarget(scope, n)
	if err != nil {
		return err
	}

	if !target.Type.IsConcreteNumeric() {
		return diagnostic.NewError(n.Pos, "shift unavailable for type: %v", target.Type)
	}

	return a.settleShiftCount(scope, target, count)
}

// analyzeAssignTarget resolves an assignment's target, rejecting one that can't be written to, and marks it mutated
func (a *analyzer) analyzeAssignTarget(scope *ir.Table, n *ir.Node) (*ir.Node, *ir.Node, error) {
	if len(n.List) != 2 {
		return nil, nil, diagnostic.NewError(n.Pos, "variable assignment missing target or expression")
	}
	target := n.List[0]
	e := n.List[1]

	if !target.IsLValue() {
		return nil, nil, diagnostic.NewError(target.Pos, "invalid assignment target: expression is not assignable")
	}

	// always synthesize the type since the lvalue already has a type
	if err := a.inferExpr(scope, target); err != nil {
		return nil, nil, err
	}

	if isConst(target) {
		return nil, nil, diagnostic.NewError(target.Pos, "invalid assignment target: cannot assign to constant %s", target.Ident())
	}
	markMutated(target)

	return target, e, nil
}

func (a *analyzer) analyzeDeclaration(scope *ir.Table, n *ir.Node) error {
	if len(n.List) != 3 {
		return diagnostic.NewError(n.Pos, "variable declaration missing components")
	}

	typeNode := n.List[1]
	e := n.List[2]

	var want *types.Type
	if typeNode != nil {
		want = typeNode.Type
	}

	// an annotation puts us in checking mode; without one there is nothing to check against
	if want != nil {
		if err := a.checkExpr(scope, e, want); err != nil {
			return err
		}
	} else if err := a.inferExpr(scope, e); err != nil {
		return err
	}

	// the variable's type lands in the symbol table, so it has to be concrete by now
	if err := a.materialize(scope, e); err != nil {
		return err
	}

	if want != nil && !types.Equal(want, e.Type) {
		return diagnostic.NewError(n.Pos, "variable declaration with mismatched types: want %v, got %v", want, e.Type)
	}

	_, err := a.registerDeclaration(scope, n, e.Type)
	return err
}

// analyzeRecGroup types a let rec
func (a *analyzer) analyzeRecGroup(scope *ir.Table, n *ir.Node) error {
	for _, decl := range n.List {
		if err := a.registerRecBinding(scope, decl); err != nil {
			return err
		}
	}

	for _, decl := range n.List {
		if err := a.analyzeFunctionBody(scope, decl.List[2]); err != nil {
			return err
		}
	}

	return nil
}

func (a *analyzer) registerRecBinding(scope *ir.Table, n *ir.Node) error {
	if len(n.List) != 3 {
		return diagnostic.NewError(n.Pos, "variable declaration missing components")
	}
	typeNode := n.List[1]
	e := n.List[2]

	if e.Op != ir.OpFunction {
		return diagnostic.NewError(e.Pos, "right-hand side of let rec must be a function literal")
	}

	if err := a.declareLambda(e); err != nil {
		return err
	}

	if typeNode != nil && !types.Equal(typeNode.Type, e.Type) {
		return diagnostic.NewError(n.Pos, "variable declaration with mismatched types: want %v, got %v", typeNode.Type, e.Type)
	}

	sym, err := a.registerDeclaration(scope, n, e.Type)
	if err != nil {
		return err
	}
	// a recursive reference is fixed at declaration, so the binding can never change
	sym.SetAttribute(ir.SAConst)

	return nil
}

func (a *analyzer) registerDeclaration(scope *ir.Table, n *ir.Node, t *types.Type) (*ir.Sym, error) {
	nameNode := n.List[0]

	// nil if the name is already declared in this scope
	sym := scope.Register(nameNode.Ident(), t, ir.SymLocal)
	if sym == nil {
		return nil, diagnostic.NewError(nameNode.Pos, "variable re-declared: %v", nameNode.Ident())
	}
	sym.Def = n.Encl()
	n.Sym = sym

	return sym, nil
}

// inferExpr synthesizes n's type from the expression alone, with no expectation from context.
func (a *analyzer) inferExpr(scope *ir.Table, n *ir.Node) error {
	switch n.Op {
	case ir.OpInt:
		n.Type = types.UntypedInt()
		return nil
	case ir.OpBool:
		n.Type = types.Bool()
		return nil
	case ir.OpNil:
		n.Type = types.UntypedNil()
		return nil
	case ir.OpPlus, ir.OpMinus, ir.OpTimes, ir.OpDiv, ir.OpBitAnd, ir.OpBitOr, ir.OpBitXor:
		return a.inferBop(scope, n)
	case ir.OpShl, ir.OpShr:
		return a.inferShift(scope, n)
	case ir.OpBitNot:
		return a.inferBitNot(scope, n)
	case ir.OpAnd, ir.OpOr:
		return a.inferLogical(scope, n)
	case ir.OpNot:
		return a.inferNot(scope, n)
	case ir.OpEqual, ir.OpNotEqual, ir.OpLess, ir.OpLessEqual, ir.OpGreater, ir.OpGreaterEqual:
		return a.inferComparison(scope, n)
	case ir.OpIdent:
		return a.inferIdent(scope, n)
	case ir.OpNegate:
		return a.inferNegate(scope, n)
	case ir.OpCall:
		return a.inferCall(scope, n)
	case ir.OpRef:
		return a.inferRef(scope, n)
	case ir.OpDeref:
		return a.inferDeref(scope, n)
	case ir.OpFunction:
		return a.inferLambda(scope, n)
	case ir.OpTuple:
		return a.inferTuple(scope, n)
	case ir.OpUnit:
		n.Type = types.Unit()
		return nil
	case ir.OpDot:
		return a.inferDot(scope, n)
	case ir.OpConditional:
		return a.inferConditional(scope, n)
	case ir.OpLoop:
		return a.inferLoop(scope, n)
	case ir.OpCast:
		return a.inferCast(scope, n)
	default:
		return diagnostic.NewError(n.Pos, "unknown expression operation: %d", n.Op)
	}
}

func (a *analyzer) inferConditional(scope *ir.Table, n *ir.Node) error {
	return a.analyzeConditional(scope, n, nil)
}

func (a *analyzer) checkConditional(scope *ir.Table, n *ir.Node, want *types.Type) error {
	if n.Type != nil {
		return a.settleConditional(scope, n, want)
	}

	return a.analyzeConditional(scope, n, want)
}

func (a *analyzer) analyzeConditional(scope *ir.Table, n *ir.Node, want *types.Type) error {
	if len(n.List) != 3 {
		return diagnostic.NewError(n.Pos, "conditional without three arguments")
	}

	condition := n.List[0]
	consequent := n.List[1]
	alternative := n.List[2]

	if err := a.inferExpr(scope, condition); err != nil {
		return err
	}
	if !types.Equal(condition.Type, types.Bool()) {
		return diagnostic.NewError(condition.Pos, "condition must be of boolean type, got %v", condition.Type)
	}

	consequentWant := want
	if alternative == nil {
		consequentWant = nil
	}
	if err := a.analyzeBranch(scope, consequent, consequentWant); err != nil {
		return err
	}

	if alternative != nil {
		if err := a.analyzeBranch(scope, alternative, want); err != nil {
			return err
		}
	}

	return a.settleConditional(scope, n, want)
}

func (a *analyzer) inferLoop(scope *ir.Table, n *ir.Node) error {
	return a.analyzeLoop(scope, n, nil)
}

func (a *analyzer) checkLoop(scope *ir.Table, n *ir.Node, want *types.Type) error {
	if n.Type != nil {
		return a.settleLoop(scope, n, want)
	}

	return a.analyzeLoop(scope, n, want)
}

func (a *analyzer) analyzeLoop(scope *ir.Table, n *ir.Node, want *types.Type) error {
	body := n.Body()
	if body == nil {
		return diagnostic.NewError(n.Pos, "loop missing body")
	}

	// breaks find their loop here while the body is analyzed
	a.loops[n] = &loopInfo{want: want}

	if err := a.checkBlock(scope, body, nil); err != nil {
		return err
	}

	// the body's value is thrown away every iteration, so it has to be unit
	if v := body.Value(); v != nil && !v.Type.IsUnit() {
		return diagnostic.NewError(v.Pos, "loop body has trailing value of type %v", v.Type)
	}

	return a.settleLoop(scope, n, want)
}

// settleLoop agrees an analyzed loop's breaks on one type
func (a *analyzer) settleLoop(scope *ir.Table, n *ir.Node, want *types.Type) error {
	breaks := a.loops[n].breaks

	// nothing breaks out, so the loop never produces a value and can be anything
	if len(breaks) == 0 {
		if want == nil {
			n.Type = types.Unit()
		} else {
			n.Type = want
		}
		return nil
	}

	target := want
	if target == nil {
		for _, b := range breaks {
			if t := breakType(b); !isUntyped(t) {
				target = t
				break
			}
		}
	}
	if target != nil {
		for _, b := range breaks {
			if v := breakValue(b); v != nil && isUntyped(v.Type) {
				if err := a.checkExpr(scope, v, target); err != nil {
					return err
				}
			}
		}
	}

	first := breakType(breaks[0])
	for _, b := range breaks[1:] {
		if t := breakType(b); !types.Equal(first, t) {
			return diagnostic.NewError(b.Pos, "loop breaks with mismatched types: %v and %v", first, t)
		}
	}

	n.Type = first

	return nil
}

func (a *analyzer) analyzeBreak(scope *ir.Table, n *ir.Node) error {
	loop, err := loopTarget(n, "break")
	if err != nil {
		return err
	}
	info := a.loops[loop]
	info.breaks = append(info.breaks, n)

	v := breakValue(n)
	if v == nil {
		return nil
	}

	// the loop's want is what every break expects of its value
	if info.want != nil {
		return a.checkExpr(scope, v, info.want)
	}

	return a.inferExpr(scope, v)
}

func (a *analyzer) analyzeContinue(n *ir.Node) error {
	_, err := loopTarget(n, "continue")
	return err
}

// loopTarget finds the loop a break or continue targets
func loopTarget(n *ir.Node, keyword string) (*ir.Node, error) {
	if loop := enclosingLoop(n); loop != nil {
		return loop, nil
	}

	// special error message if this was called from a closure inside a loop
	if n.Predecessor(ir.OpLoop) != nil {
		return nil, diagnostic.NewError(n.Pos, "%s inside a closure cannot exit an enclosing loop", keyword)
	}

	return nil, diagnostic.NewError(n.Pos, "%s statement appears outside of a loop", keyword)
}

// enclosingLoop finds the loop a break or continue in n targets, which never lies outside n's function
func enclosingLoop(n *ir.Node) *ir.Node {
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		switch curr.Op {
		case ir.OpLoop:
			return curr
		case ir.OpFunction:
			return nil
		}
	}

	return nil
}

func breakValue(b *ir.Node) *ir.Node {
	if len(b.List) == 0 {
		return nil
	}

	return b.List[0]
}

func breakType(b *ir.Node) *types.Type {
	if v := breakValue(b); v != nil {
		return v.Type
	}

	return types.Unit()
}

func (a *analyzer) analyzeBranch(scope *ir.Table, b *ir.Node, want *types.Type) error {
	if b.Op == ir.OpConditional {
		// if/elif
		return a.analyzeConditional(scope, b, want)
	}

	// else
	return a.checkBlock(scope, b, want)
}

// settleConditional agrees an analyzed conditional's branches on one type
func (a *analyzer) settleConditional(scope *ir.Table, n *ir.Node, want *types.Type) error {
	consequent := n.List[1]
	alternative := n.List[2]

	// if there's no alternative make sure the consequent doesn't want to produce a value
	if alternative == nil {
		if t := branchType(consequent); !a.terminates(consequent) && !t.IsUnit() {
			return diagnostic.NewError(branchValue(consequent).Pos, "conditional without alternative has consequent of type %v", t)
		}
		n.Type = types.Unit()
		return nil
	}

	// make sure diverging branches don't contribute to type checking
	var live []*ir.Node
	if !a.terminates(consequent) {
		live = append(live, consequent)
	}
	if !a.terminates(alternative) {
		live = append(live, alternative)
	}

	// every branch diverges, so the conditional can be anything
	if len(live) == 0 {
		if want == nil {
			n.Type = types.Unit()
		} else {
			n.Type = want
		}
		return nil
	}

	target := want
	if target == nil {
		for _, b := range live {
			if t := branchType(b); !isUntyped(t) {
				target = t
				break
			}
		}
	}
	if target != nil {
		for _, b := range live {
			if v := branchValue(b); v != nil && isUntyped(v.Type) {
				if err := a.checkExpr(scope, v, target); err != nil {
					return err
				}
			}
		}
	}

	if len(live) == 2 && !types.Equal(branchType(consequent), branchType(alternative)) {
		return diagnostic.NewError(n.Pos, "conditional branches with mismatched types: %v and %v", branchType(consequent), branchType(alternative))
	}

	n.Type = branchType(live[0])

	return nil
}

// branchValue returns the node a conditional's branch produces its value from
func branchValue(b *ir.Node) *ir.Node {
	// an elif produces whatever the conditional it chains to does
	if b.Op == ir.OpConditional {
		return b
	}

	return b.Value()
}

func branchType(b *ir.Node) *types.Type {
	if v := branchValue(b); v != nil {
		return v.Type
	}

	return types.Unit()
}

func (a *analyzer) inferNot(scope *ir.Table, n *ir.Node) error {
	if len(n.List) != 1 {
		return diagnostic.NewError(n.Pos, "not without an argument")
	}

	child := n.List[0]

	if err := a.inferExpr(scope, child); err != nil {
		return err
	}

	if !types.Equal(child.Type, types.Bool()) {
		return diagnostic.NewError(n.Pos, "not on non-boolean type: %v", child.Type)
	}

	n.Type = types.Bool()

	return nil
}

func (a *analyzer) inferLogical(scope *ir.Table, n *ir.Node) error {
	left, right, err := bopOperands(n)
	if err != nil {
		return err
	}

	for _, e := range []*ir.Node{left, right} {
		if err := a.inferExpr(scope, e); err != nil {
			return err
		}
		if !types.Equal(e.Type, types.Bool()) {
			return diagnostic.NewError(e.Pos, "logical operation on non-boolean type: %v", e.Type)
		}
	}

	n.Type = types.Bool()

	return nil
}

func (a *analyzer) inferComparison(scope *ir.Table, n *ir.Node) error {
	left, right, err := bopOperands(n)
	if err != nil {
		return err
	}

	if err := a.inferExpr(scope, left); err != nil {
		return err
	}
	if err := a.inferExpr(scope, right); err != nil {
		return err
	}

	if isUntyped(left.Type) && !isUntyped(right.Type) {
		if err := a.checkExpr(scope, left, right.Type); err != nil {
			return err
		}
	} else if isUntyped(right.Type) && !isUntyped(left.Type) {
		if err := a.checkExpr(scope, right, left.Type); err != nil {
			return err
		}
	}

	if err := a.materialize(scope, left); err != nil {
		return err
	}
	if err := a.materialize(scope, right); err != nil {
		return err
	}

	if !types.Equal(left.Type, right.Type) {
		return diagnostic.NewError(n.Pos, "comparison with mismatched types: %v and %v", left.Type, right.Type)
	}

	if isOrdering(n.Op) && !left.Type.IsConcreteNumeric() {
		return diagnostic.NewError(n.Pos, "ordering comparison unavailable for type: %v", left.Type)
	}
	if !isComparable(left.Type) {
		return diagnostic.NewError(n.Pos, "equality comparison unavailable for type: %v", left.Type)
	}

	n.Type = types.Bool()

	return nil
}

func (a *analyzer) checkExpr(scope *ir.Table, n *ir.Node, want *types.Type) error {
	switch n.Op {
	case ir.OpInt:
		return checkIntValue(n, n.Val.(*big.Int), n.Pos, want)
	case ir.OpNil:
		return a.checkNil(n, want)
	case ir.OpPlus, ir.OpMinus, ir.OpTimes, ir.OpDiv, ir.OpBitAnd, ir.OpBitOr, ir.OpBitXor:
		return a.checkBop(scope, n, want)
	case ir.OpShl, ir.OpShr:
		return a.checkShift(scope, n, want)
	case ir.OpBitNot:
		return a.checkBitNot(scope, n, want)
	case ir.OpNegate:
		return a.checkNegate(scope, n, want)
	case ir.OpTuple:
		return a.checkTuple(scope, n, want)
	case ir.OpConditional:
		return a.checkConditional(scope, n, want)
	case ir.OpLoop:
		return a.checkLoop(scope, n, want)
	default:
		// nothing to push down, so synthesize and let the caller compare
		return a.inferExpr(scope, n)
	}
}

func (a *analyzer) checkNil(n *ir.Node, want *types.Type) error {
	if !want.IsPointer() {
		return diagnostic.NewError(n.Pos, "nil used outside of pointer context")
	}
	n.Type = want
	return nil
}

// materialize settles any untyped part of n's type on its default
func (a *analyzer) materialize(scope *ir.Table, n *ir.Node) error {
	// nil has no default
	if n.Type.IsUntypedNil() {
		return diagnostic.NewError(n.Pos, "nil used outside of pointer context")
	}

	defaultType := n.Type.ToDefault()
	if types.Equal(defaultType, n.Type) {
		return nil
	}

	if err := a.checkExpr(scope, n, defaultType); err != nil {
		return err
	}
	if !types.Equal(n.Type, defaultType) {
		return diagnostic.NewError(n.Pos, "unable to resolve incomplete type: want %v, got %v", defaultType, n.Type)
	}

	return nil
}

func (a *analyzer) inferDot(scope *ir.Table, n *ir.Node) error {
	if len(n.List) != 2 {
		return diagnostic.NewError(n.Pos, "dot without two elements")
	}

	left := n.List[0]
	if err := a.inferExpr(scope, left); err != nil {
		return err
	}
	if !left.Type.IsTuple() {
		// TODO: Way in the future expand this out to idents for record access
		return diagnostic.NewError(n.Pos, "dot on non-tuple type: %v", left.Type)
	}

	right := n.List[1]
	if right.Op != ir.OpInt {
		return diagnostic.NewError(right.Pos, "tuples must be accessed with integer literals")
	}
	if err := a.inferExpr(scope, right); err != nil {
		return err
	}

	// synthesized rather than checked so that an out-of-range field reports as such rather than as an overflow
	rightVal := right.Val.(*big.Int)
	if !rightVal.IsInt64() || rightVal.Sign() < 0 || rightVal.Int64() >= int64(len(left.Type.Params())) {
		return diagnostic.NewError(right.Pos, "field %v out-of-range for tuple %v", rightVal, left.Type)
	}

	right.Type = types.Int()

	n.Type = left.Type.Params()[rightVal.Int64()]
	return nil
}

func (a *analyzer) inferTuple(scope *ir.Table, n *ir.Node) error {
	typeList := make([]*types.Type, len(n.List))
	for i, e := range n.List {
		if err := a.inferExpr(scope, e); err != nil {
			return err
		}
		if err := a.materialize(scope, e); err != nil {
			return err
		}

		typeList[i] = e.Type
	}

	n.Type = types.Tuple(typeList)

	return nil
}

// checkTuple pushes each component of want into the element sitting at that position.
func (a *analyzer) checkTuple(scope *ir.Table, n *ir.Node, want *types.Type) error {
	if !want.IsTuple() || len(want.Params()) != len(n.List) {
		return a.inferTuple(scope, n)
	}

	typeList := make([]*types.Type, len(n.List))
	for i, e := range n.List {
		if err := a.checkExpr(scope, e, want.Params()[i]); err != nil {
			return err
		}
		if err := a.materialize(scope, e); err != nil {
			return err
		}

		typeList[i] = e.Type
	}

	n.Type = types.Tuple(typeList)

	return nil
}

func (a *analyzer) inferLambda(scope *ir.Table, n *ir.Node) error {
	if err := a.declareLambda(n); err != nil {
		return err
	}

	return a.analyzeFunctionBody(scope, n)
}

// declareLambda settles a lambda's label and type from its signature
func (a *analyzer) declareLambda(n *ir.Node) error {
	if n.Signature.Name.Ident() != "" {
		return diagnostic.NewError(n.Pos, "lambda functions must not be named")
	}

	encl := n.Encl()
	if encl == nil {
		return diagnostic.NewError(n.Pos, "lambda without enclosing function")
	}

	n.Signature.Label = fmt.Sprintf("%s.func%d", encl.Signature.Label, encl.NextClosureCount())

	sigType, err := a.signatureType(n)
	if err != nil {
		return err
	}
	n.Type = sigType

	a.lambdas = append(a.lambdas, n)

	return nil
}

func (a *analyzer) inferRef(scope *ir.Table, n *ir.Node) error {
	if len(n.List) < 1 {
		return diagnostic.NewError(n.Pos, "ref without argument")
	}

	sub := n.List[0]

	if !sub.IsLValue() {
		return diagnostic.NewError(sub.Pos, "cannot take reference of non-addressable expression")
	}

	if err := a.inferExpr(scope, sub); err != nil {
		return err
	}

	if isConst(sub) {
		return diagnostic.NewError(sub.Pos, "cannot take reference of constant %s", sub.Ident())
	}
	// a pointer can be written through later, so we mark it as mutated to be safe
	markMutated(sub)

	n.Type = types.Pointer(sub.Type)

	return nil
}

func (a *analyzer) inferDeref(scope *ir.Table, n *ir.Node) error {
	if len(n.List) < 1 {
		return diagnostic.NewError(n.Pos, "deref without argument")
	}

	sub := n.List[0]
	if err := a.inferExpr(scope, sub); err != nil {
		return err
	}

	if !sub.Type.IsPointer() {
		return diagnostic.NewError(n.Pos, "dereference of a non-pointer type")
	}

	n.Type = sub.Type.Result()

	return nil
}

func (a *analyzer) inferCall(scope *ir.Table, n *ir.Node) error {
	if len(n.List) < 1 {
		return diagnostic.NewError(n.Pos, "call without a callee")
	}

	callee := n.List[0]
	if err := a.inferExpr(scope, callee); err != nil {
		return err
	}

	if !callee.Type.IsFunction() {
		return diagnostic.NewError(n.Pos, "function call on non-function")
	}

	args := n.List[1:]
	params := callee.Type.Params()

	if len(params) != len(args) {
		return diagnostic.NewError(n.Pos, "mismatched number of arguments: wanted %d, got %d", len(params), len(args))
	}

	for i := range args {
		arg := args[i]
		param := params[i]

		if err := a.checkExpr(scope, arg, param); err != nil {
			return err
		}

		if !types.Equal(param, arg.Type) {
			return diagnostic.NewError(arg.Pos, "type mismatch for call argument: wanted %v, got %v", param, arg.Type)
		}
	}

	n.Type = callee.Type.Result()

	return nil
}

func (a *analyzer) inferNegate(scope *ir.Table, n *ir.Node) error {
	e, err := negateOperand(n)
	if err != nil {
		return err
	}

	if err := a.inferExpr(scope, e); err != nil {
		return err
	}
	if !isNegatable(e.Type) {
		return diagnostic.NewError(n.Pos, "negation unavailable for type: %v", e.Type)
	}

	n.Type = e.Type

	return nil
}

func (a *analyzer) checkNegate(scope *ir.Table, n *ir.Node, want *types.Type) error {
	e, err := negateOperand(n)
	if err != nil {
		return err
	}

	// check a negated literal against its actual negated value
	if e.Op == ir.OpInt {
		if err := checkIntValue(e, new(big.Int).Neg(e.Val.(*big.Int)), n.Pos, want); err != nil {
			return err
		}
	} else if err := a.checkExpr(scope, e, want); err != nil {
		return err
	}
	if !isNegatable(e.Type) {
		return diagnostic.NewError(n.Pos, "negation unavailable for type: %v", e.Type)
	}

	n.Type = e.Type

	return nil
}

func negateOperand(n *ir.Node) (*ir.Node, error) {
	if len(n.List) != 1 {
		return nil, diagnostic.NewError(n.Pos, "negation without an argument")
	}

	return n.List[0], nil
}

func (a *analyzer) inferBitNot(scope *ir.Table, n *ir.Node) error {
	e, err := bitNotOperand(n)
	if err != nil {
		return err
	}

	if err := a.inferExpr(scope, e); err != nil {
		return err
	}

	return settleBitNot(n, e)
}

func (a *analyzer) checkBitNot(scope *ir.Table, n *ir.Node, want *types.Type) error {
	e, err := bitNotOperand(n)
	if err != nil {
		return err
	}

	if err := a.checkExpr(scope, e, want); err != nil {
		return err
	}

	return settleBitNot(n, e)
}

func settleBitNot(n *ir.Node, e *ir.Node) error {
	if !isNumeric(e.Type) {
		return diagnostic.NewError(n.Pos, "bitwise not unavailable for type: %v", e.Type)
	}

	n.Type = e.Type

	return nil
}

func bitNotOperand(n *ir.Node) (*ir.Node, error) {
	if len(n.List) != 1 {
		return nil, diagnostic.NewError(n.Pos, "bitwise not without an argument")
	}

	return n.List[0], nil
}

func (a *analyzer) inferShift(scope *ir.Table, n *ir.Node) error {
	value, count, err := bopOperands(n)
	if err != nil {
		return err
	}

	if err := a.inferExpr(scope, value); err != nil {
		return err
	}

	return a.settleShift(scope, n, value, count)
}

func (a *analyzer) checkShift(scope *ir.Table, n *ir.Node, want *types.Type) error {
	value, count, err := bopOperands(n)
	if err != nil {
		return err
	}

	if err := a.checkExpr(scope, value, want); err != nil {
		return err
	}

	return a.settleShift(scope, n, value, count)
}

func (a *analyzer) settleShift(scope *ir.Table, n *ir.Node, value *ir.Node, count *ir.Node) error {
	if !isNumeric(value.Type) {
		return diagnostic.NewError(n.Pos, "shift unavailable for type: %v", value.Type)
	}

	if err := a.settleShiftCount(scope, value, count); err != nil {
		return err
	}

	n.Type = value.Type

	return nil
}

func (a *analyzer) settleShiftCount(scope *ir.Table, value *ir.Node, count *ir.Node) error {
	if err := a.inferExpr(scope, count); err != nil {
		return err
	}

	if count.Type.IsUntypedNumeric() {
		if err := a.checkExpr(scope, count, types.Uint()); err != nil {
			return err
		}
	}

	if !count.Type.IsUnsigned() {
		return diagnostic.NewError(count.Pos, "shift count must be an unsigned integer type, got %v", count.Type)
	}

	// an untyped value has no width yet; this runs again once it settles on a type
	if !value.Type.IsConcreteNumeric() {
		return nil
	}

	// only a literal count is size checked
	if count.Op != ir.OpInt {
		return nil
	}

	bits := value.Type.Size() * 8
	if c := count.Val.(*big.Int); c.Cmp(big.NewInt(int64(bits))) >= 0 {
		return diagnostic.NewError(count.Pos, "shift count %v is too large for %v, which is %d bits wide", c, value.Type, bits)
	}

	return nil
}

func (a *analyzer) inferCast(scope *ir.Table, n *ir.Node) error {
	if len(n.List) != 2 {
		return diagnostic.NewError(n.Pos, "cast without a type and an operand")
	}

	target := n.List[0].Type
	e := n.List[1]

	if !target.IsConcreteNumeric() {
		return diagnostic.NewError(n.List[0].Pos, "cast to non-integer type: %v", target)
	}

	if err := a.inferExpr(scope, e); err != nil {
		return err
	}

	// a constant must fit its target rather than wrapping into it
	if e.Type.IsUntypedNumeric() {
		if err := a.checkExpr(scope, e, target); err != nil {
			return err
		}
	}

	if !e.Type.IsConcreteNumeric() {
		return diagnostic.NewError(e.Pos, "cast from non-integer type: %v", e.Type)
	}

	n.Type = target

	return nil
}

func (a *analyzer) inferIdent(scope *ir.Table, n *ir.Node) error {
	existingSym := scope.Sym(n.Ident())
	if existingSym == nil {
		return diagnostic.NewError(n.Pos, "variable used before declaration: %v", n.Ident())
	}

	n.Type = existingSym.Type
	n.Sym = existingSym

	// make sure this usage's direct enclosing function captures the sym
	n.Encl().Capture(existingSym)

	return nil
}

func (a *analyzer) inferBop(scope *ir.Table, n *ir.Node) error {
	left, right, err := bopOperands(n)
	if err != nil {
		return err
	}

	if err := a.inferExpr(scope, left); err != nil {
		return err
	}
	if err := a.inferExpr(scope, right); err != nil {
		return err
	}

	return a.settleBop(scope, n, left, right)
}

func (a *analyzer) checkBop(scope *ir.Table, n *ir.Node, want *types.Type) error {
	left, right, err := bopOperands(n)
	if err != nil {
		return err
	}

	if err := a.checkExpr(scope, left, want); err != nil {
		return err
	}
	if err := a.checkExpr(scope, right, want); err != nil {
		return err
	}

	return a.settleBop(scope, n, left, right)
}

// settleBop resolves an operand still left untyped against a concrete sibling
func (a *analyzer) settleBop(scope *ir.Table, n *ir.Node, left *ir.Node, right *ir.Node) error {
	switch {
	case left.Type.IsUntypedNumeric() && right.Type.IsConcreteNumeric():
		if err := a.checkExpr(scope, left, right.Type); err != nil {
			return err
		}
	case left.Type.IsConcreteNumeric() && right.Type.IsUntypedNumeric():
		if err := a.checkExpr(scope, right, left.Type); err != nil {
			return err
		}
	}

	if !types.Equal(left.Type, right.Type) {
		return diagnostic.NewError(n.Pos, "binary operation with mismatched types: %v and %v", left.Type, right.Type)
	}

	// restrict what can be added to numeric types; two untyped operands stay untyped until materialized
	if !isNumeric(left.Type) {
		return diagnostic.NewError(n.Pos, "binary operation unavailable for type: %v", left.Type)
	}

	n.Type = left.Type

	return nil
}

func bopOperands(n *ir.Node) (*ir.Node, *ir.Node, error) {
	if len(n.List) != 2 {
		return nil, nil, diagnostic.NewError(n.Pos, "binary operator without two operands")
	}

	return n.List[0], n.List[1], nil
}

func isNumeric(t *types.Type) bool {
	return t.IsConcreteNumeric() || t.IsUntypedNumeric()
}

func isNegatable(t *types.Type) bool {
	return isNumeric(t) && !t.IsUnsigned()
}

func isUntyped(t *types.Type) bool {
	return t.IsUntypedNumeric() || t.IsUntypedNil()
}

func isComparable(t *types.Type) bool {
	return t.IsConcreteNumeric() || t.IsPointer() || types.Equal(t, types.Bool())
}

func isOrdering(op ir.Op) bool {
	switch op {
	case ir.OpLess, ir.OpLessEqual, ir.OpGreater, ir.OpGreaterEqual:
		return true
	default:
		return false
	}
}

// terminates reports whether control cannot flow past n.
func (a *analyzer) terminates(n *ir.Node) bool {
	if n == nil {
		return false
	}

	switch n.Op {
	case ir.OpReturn, ir.OpBreak, ir.OpContinue:
		return true
	case ir.OpBlock:
		return len(n.List) > 0 && a.terminates(n.List[len(n.List)-1])
	case ir.OpConditional:
		// without an alternative, control falls through when the condition fails
		return n.List[2] != nil && a.terminates(n.List[1]) && a.terminates(n.List[2])
	case ir.OpLoop:
		// only a break gets control out of a loop
		return len(a.loops[n].breaks) == 0
	default:
		return false
	}
}

func isConst(n *ir.Node) bool {
	return n.Op == ir.OpIdent && n.Sym.Attribute(ir.SAConst)
}

func markMutated(n *ir.Node) {
	// loop through a dot chain to get to the actual thing being written to
	for n.Op == ir.OpDot {
		n = n.List[0]
	}
	// only mark bare variables since derefs write through
	if n.Op == ir.OpIdent {
		n.Sym.Observe(ir.SOMutated)
	}
}

func (a *analyzer) registerGlobalFunction(scope *ir.Table, f *ir.Node) error {
	if f.Signature.Name.Ident() == "" {
		return diagnostic.NewError(f.Pos, "global functions must be named")
	}

	f.Signature.Label = f.Signature.Name.Ident()

	sigType, err := a.signatureType(f)
	if err != nil {
		return err
	}

	if f.Signature.Name.Ident() == "main" && !sigType.Result().IsConcreteNumeric() {
		return diagnostic.NewError(f.Pos, "main must return an integer type, got %v", sigType.Result())
	}

	f.Type = sigType

	name := f.Signature.Name
	sym := scope.Register(name.Ident(), f.Type, ir.SymFunc)
	if sym == nil {
		return diagnostic.NewError(name.Pos, "symbol '%s' already declared", name.Ident())
	}
	sym.SetAttribute(ir.SAConst) // a global function's name always refers to that function
	f.Sym = sym

	return nil
}

func (a *analyzer) analyzeFunctionBody(scope *ir.Table, f *ir.Node) error {
	paramScope := scope.NewChild()

	for _, p := range f.Signature.Params {
		pName := p.List[0]
		sym := paramScope.Register(pName.Ident(), p.Type, ir.SymParam)
		if sym == nil {
			return diagnostic.NewError(pName.Pos, "parameter '%s' already declared", pName.Ident())
		}
		sym.Def = f
		p.Sym = sym
	}

	// analyze function body, whose trailing value is the return value
	body := f.Body()
	if err := a.checkBlock(paramScope, body, f.Type.Result()); err != nil {
		return err
	}

	if v := body.Value(); v != nil {
		return matchResult(f, v)
	}

	// TODO: point this at the body's closing brace instead of the function's start once nodes carry an end position
	if !a.terminates(body) && !f.Type.Result().IsUnit() {
		return diagnostic.NewError(f.Pos, "missing return at end of function")
	}

	return nil
}

// checkBlock types a block's statements in a new scope
func (a *analyzer) checkBlock(scope *ir.Table, body *ir.Node, want *types.Type) error {
	blockScope := scope.NewChild()

	stmts := body.Stmts()
	for i, s := range stmts {
		if err := a.analyzeStmt(blockScope, s); err != nil {
			return err
		}

		if a.terminates(s) && i < len(body.List)-1 {
			return diagnostic.NewError(body.List[i+1].Pos, "unreachable code")
		}
	}

	v := body.Value()
	if v == nil {
		return nil
	}
	if want != nil {
		return a.checkExpr(blockScope, v, want)
	}

	return a.inferExpr(blockScope, v)
}

// signatureType resolves a function node's parameter and result types into the function's own type.
func (a *analyzer) signatureType(f *ir.Node) (*types.Type, error) {
	var paramTypes []*types.Type
	for _, p := range f.Signature.Params {
		if err := a.analyzeParam(p); err != nil {
			return nil, err
		}
		paramTypes = append(paramTypes, p.Type)
	}

	// an omitted result type means the function returns unit
	resultType := types.Unit()
	if f.Signature.Result != nil {
		resultType = f.Signature.Result.Type
	}

	return types.Function(paramTypes, resultType), nil
}

func (a *analyzer) analyzeParam(p *ir.Node) error {
	if len(p.List) != 2 {
		return diagnostic.NewError(p.Pos, "parameter missing type")
	}

	// pull the resolved type from the type node (List[1], after the name) up into the param node
	p.Type = p.List[1].Type

	return nil
}

func (a *analyzer) analyzeReturn(scope *ir.Table, r *ir.Node) error {
	currentFunc := r.Predecessor(ir.OpFunction)

	if currentFunc == nil {
		return diagnostic.NewError(r.Pos, "return statement appears outside of a function definition")
	}
	if len(r.List) > 0 {
		return a.checkResult(scope, currentFunc, r.List[0])
	}

	// returning nothing; expect function to return unit type
	if !currentFunc.Type.Result().IsUnit() {
		return diagnostic.NewError(r.Pos, "empty return for function that returns concrete value")
	}

	return nil
}

func (a *analyzer) checkResult(scope *ir.Table, f *ir.Node, e *ir.Node) error {
	if err := a.checkExpr(scope, e, f.Type.Result()); err != nil {
		return err
	}

	return matchResult(f, e)
}

// matchResult rejects e, already checked against f's return type, if it did not settle on that type
func matchResult(f *ir.Node, e *ir.Node) error {
	expectedOut := f.Type.Result()

	if !types.Equal(e.Type, expectedOut) {
		return diagnostic.NewError(e.Pos, "return value type does not match type of function signature. expected %v, got %v", expectedOut, e.Type)
	}

	return nil
}

// checkIntValue types integer literal i against want, rejecting it when val will not fit
func checkIntValue(i *ir.Node, val *big.Int, pos diagnostic.Pos, want *types.Type) error {
	i.Type = types.UntypedInt()

	if want.IsConcreteNumeric() {
		lo, hi := intBounds(want)
		if val.Cmp(hi) > 0 || val.Cmp(lo) < 0 {
			return diagnostic.NewError(pos, "overflow: integer value %v out of range for type %v", val, want)
		}
		i.Type = want
	}

	return nil
}

func intBounds(t *types.Type) (*big.Int, *big.Int) {
	bits := uint(t.Size() * 8)

	if t.IsUnsigned() {
		hi := new(big.Int).Lsh(big.NewInt(1), bits)
		return big.NewInt(0), hi.Sub(hi, big.NewInt(1))
	}

	hi := new(big.Int).Lsh(big.NewInt(1), bits-1)
	lo := new(big.Int).Neg(hi)
	return lo, hi.Sub(hi, big.NewInt(1))
}

package parser

import (
	"errors"

	"github.com/chenota/acc/internal/diagnostic"
	"github.com/chenota/acc/internal/ir"
	"github.com/chenota/acc/internal/lexer"
)

func ParseProgram(t *lexer.TokenList) ([]*ir.Node, error) {
	var globalStmts []*ir.Node

	p := &parser{
		t: t,
	}

	// consume functions until we can't
	for {
		if s, ok := p.parseFunction(); ok {
			globalStmts = append(globalStmts, s)
		} else {
			break
		}
	}

	// if not enough tokens were consumed then there was a parsing error
	if !t.Empty() {
		if p.err == nil {
			return nil, errors.New("unknown parsing error: could not parse entire file")
		}
		return nil, p.err
	}

	// final pass link children to parents
	for _, s := range globalStmts {
		link(s)
	}

	return globalStmts, nil
}

// link points every node in n's subtree at its direct parent.
func link(n *ir.Node) {
	for child := range n.Children() {
		child.Parent = n
		link(child)
	}
}

func (p *parser) parseBlock() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:  ir.OpBlock,
		Pos: p.t.Pos(),
	}

	_, ok := p.t.Expect(lexer.KLBracket)
	if !ok {
		p.markErr("expected opening bracket '{'")
		p.t.Restore(loc)
		return nil, false
	}

	var stmts []*ir.Node
	for {
		s, ok := p.parseStmt()
		if !ok {
			break
		}
		stmts = append(stmts, s)
	}

	// a trailing expression with no semicolon is the block's value
	if e, ok := p.parseExpr(); ok {
		stmts = append(stmts, e)
		n.SetAttribute(ir.AHasValue)
	}
	n.List = stmts

	_, ok = p.t.Expect(lexer.KRBracket)
	if !ok {
		p.markErr("expected closing bracket '}' to match opening bracket")
		p.t.Restore(loc)
		return nil, false
	}

	return n, true
}

// parseIdent consumes an identifier token and wraps it in an OpIdent node
func (p *parser) parseIdent() (*ir.Node, bool) {
	tok, ok := p.t.Expect(lexer.KIdentifier)
	if !ok {
		return nil, false
	}
	return &ir.Node{
		Op:  ir.OpIdent,
		Pos: tok.Pos,
		Val: tok.Text,
	}, true
}

func (p *parser) parseStmt() (*ir.Node, bool) {
	loc := p.t.Mark()

	if n, ok := p.parseDeclaration(); ok {
		return n, true
	}

	if n, ok := p.parseAssignment(); ok {
		return n, true
	}

	if n, ok := p.parseAssignmentOp(); ok {
		return n, true
	}

	if n, ok := p.parseReturn(); ok {
		return n, true
	}

	if n, ok := p.parseBreak(); ok {
		return n, true
	}

	if n, ok := p.parseContinue(); ok {
		return n, true
	}

	if n, ok := p.parseExpr(); ok {
		if _, ok = p.t.Expect(lexer.KSemicolon); !ok {
			p.markErr("expected semicolon")
			p.t.Restore(loc)
			return nil, false
		}

		return n, true
	}

	p.markErr("expected valid statement")
	return nil, false
}

// parseConditional parses an if (or elif)
func (p *parser) parseConditional(head lexer.TokenKind) (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:   ir.OpConditional,
		Pos:  p.t.Pos(),
		List: make([]*ir.Node, 3),
	}

	if _, ok := p.t.Expect(head); !ok {
		p.t.Restore(loc)
		return nil, false
	}

	cond, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List[0] = cond

	then, ok := p.parseBlock()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List[1] = then

	// an elif is an else whose body is another conditional
	if tok, ok := p.t.Peek(); ok && tok.Kind == lexer.KElifKw {
		alt, ok := p.parseConditional(lexer.KElifKw)
		if !ok {
			p.t.Restore(loc)
			return nil, false
		}
		n.List[2] = alt
	} else if _, ok := p.t.Expect(lexer.KElseKw); ok {
		alt, ok := p.parseBlock()
		if !ok {
			p.t.Restore(loc)
			return nil, false
		}
		n.List[2] = alt
	}

	return n, true
}

func (p *parser) parseBreak() (*ir.Node, bool) {
	loc := p.t.Mark()
	pos := p.t.Pos()

	n := &ir.Node{
		Op:  ir.OpBreak,
		Pos: pos,
	}

	if _, ok := p.t.Expect(lexer.KBreakKw); !ok {
		p.t.Restore(loc)
		return nil, false
	}

	// optional break-with value
	if e, ok := p.parseExpr(); ok {
		n.List = []*ir.Node{e}
	}

	if _, ok := p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon after break")
		p.t.Restore(loc)
		return nil, false
	}

	return n, true
}

func (p *parser) parseContinue() (*ir.Node, bool) {
	loc := p.t.Mark()
	pos := p.t.Pos()

	if _, ok := p.t.Expect(lexer.KContinueKw); !ok {
		p.t.Restore(loc)
		return nil, false
	}

	if _, ok := p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon after continue")
		p.t.Restore(loc)
		return nil, false
	}

	return &ir.Node{
		Op:  ir.OpContinue,
		Pos: pos,
	}, true
}

func (p *parser) parseLoop() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:  ir.OpLoop,
		Pos: p.t.Pos(),
	}

	if _, ok := p.t.Expect(lexer.KLoopKw); !ok {
		p.t.Restore(loc)
		return nil, false
	}

	body, ok := p.parseBlock()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List = []*ir.Node{body}

	return n, true
}

func (p *parser) parseAssignmentOp() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Pos: p.t.Pos(),
	}

	// blindly parse the target as an expression; lvalue validity is enforced in semantic analysis
	target, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}

	// as with plain assignment, no operator means this was never an assignment operation
	opToken, ok := p.t.Peek()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}

	var op ir.Op
	switch opToken.Kind {
	case lexer.KPlusEq:
		op = ir.OpPlusEq
	case lexer.KMinusEq:
		op = ir.OpMinusEq
	case lexer.KMulEq:
		op = ir.OpTimesEq
	case lexer.KDivEq:
		op = ir.OpDivEq
	case lexer.KBitAndEq:
		op = ir.OpBitAndEq
	case lexer.KBitOrEq:
		op = ir.OpBitOrEq
	case lexer.KBitXorEq:
		op = ir.OpBitXorEq
	case lexer.KShlEq:
		op = ir.OpShlEq
	case lexer.KShrEq:
		op = ir.OpShrEq
	default:
		p.t.Restore(loc)
		return nil, false
	}
	p.t.Advance()
	n.Op = op

	e, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List = []*ir.Node{target, e}

	if _, ok = p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon")
		p.t.Restore(loc)
		return nil, false
	}

	return n, true
}

func (p *parser) parseDeclaration() (*ir.Node, bool) {
	loc := p.t.Mark()
	pos := p.t.Pos()

	if _, ok := p.t.Expect(lexer.KLetKw); !ok {
		p.markErr("expected let keyword")
		p.t.Restore(loc)
		return nil, false
	}

	_, rec := p.t.Expect(lexer.KRecKw)

	first, ok := p.parseBinding(pos)
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	bindings := []*ir.Node{first}

	for {
		tok, ok := p.t.Peek()
		if !ok || tok.Kind != lexer.KAndKw {
			break
		}
		if !rec {
			p.markErr("and bindings are only allowed after let rec")
			p.t.Restore(loc)
			return nil, false
		}
		p.t.Advance()

		b, ok := p.parseBinding(tok.Pos)
		if !ok {
			p.t.Restore(loc)
			return nil, false
		}
		bindings = append(bindings, b)
	}

	if _, ok := p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon")
		p.t.Restore(loc)
		return nil, false
	}

	if !rec {
		return first, true
	}

	return &ir.Node{
		Op:   ir.OpRecGroup,
		Pos:  pos,
		List: bindings,
	}, true
}

func (p *parser) parseBinding(pos diagnostic.Pos) (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:   ir.OpDeclaration,
		Pos:  pos,
		List: make([]*ir.Node, 3),
	}

	name, ok := p.parseIdent()
	if !ok {
		p.markErr("expected identifier in variable declaration")
		p.t.Restore(loc)
		return nil, false
	}
	n.List[0] = name

	if varType, ok := p.parseType(); ok {
		n.List[1] = varType
	}

	if _, ok := p.t.Expect(lexer.KEqual); !ok {
		p.markErr("expected equal sign in variable declaration")
		p.t.Restore(loc)
		return nil, false
	}

	e, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List[2] = e

	return n, true
}

func (p *parser) parseAssignment() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:  ir.OpAssignment,
		Pos: p.t.Pos(),
	}

	// blindly parse the target as an expression; lvalue validity is enforced in semantic analysis
	target, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}

	if _, ok := p.t.Expect(lexer.KEqual); !ok {
		p.t.Restore(loc)
		return nil, false
	}

	e, ok := p.parseExpr()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List = []*ir.Node{target, e}

	if _, ok = p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon")
		p.t.Restore(loc)
		return nil, false
	}

	return n, true
}

func (p *parser) parseReturn() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:  ir.OpReturn,
		Pos: p.t.Pos(),
	}

	if _, ok := p.t.Expect(lexer.KReturnKw); !ok {
		p.markErr("expected return keyword")
		p.t.Restore(loc)
		return nil, false
	}

	e, ok := p.parseExpr()
	if ok {
		n.List = []*ir.Node{e}
	}

	if _, ok = p.t.Expect(lexer.KSemicolon); !ok {
		p.markErr("expected semicolon")
		p.t.Restore(loc)
		return nil, false
	}

	return n, true
}

func (p *parser) parseFunction() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:        ir.OpFunction,
		Pos:       p.t.Pos(),
		Signature: ir.NewSignature(),
	}

	_, ok := p.t.Expect(lexer.KFunKw)
	if !ok {
		p.markErr("expected fun keyword")
		p.t.Restore(loc)
		return nil, false
	}

	if name, ok := p.parseIdent(); ok {
		n.Signature.Name = name
	} else {
		// no name means anonymous function
		n.Signature.Name = nil
	}

	if _, ok := p.t.Expect(lexer.KLParen); !ok {
		p.markErr("expected open parenthesis")
		p.t.Restore(loc)
		return nil, false
	}

	var params []*ir.Node
	for {
		if _, ok := p.t.Expect(lexer.KRParen); ok {
			break
		}

		param, ok := p.parseParam()
		if !ok {
			p.t.Restore(loc)
			return nil, false
		}
		params = append(params, param)

		// a comma allows another parameter or a closing parenthesis
		if _, ok := p.t.Expect(lexer.KComma); ok {
			continue
		}

		if _, ok := p.t.Expect(lexer.KRParen); !ok {
			p.markErr("expected ',' or closing parenthesis to match open parenthesis")
			p.t.Restore(loc)
			return nil, false
		}
		break
	}
	n.Signature.Params = params

	if _, ok := p.t.Expect(lexer.KArrow); ok {
		returnType, ok := p.parseType()
		if !ok {
			p.t.Restore(loc)
			return nil, false
		}
		n.Signature.Result = returnType
	}

	body, ok := p.parseBlock()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List = []*ir.Node{body}

	return n, true
}

func (p *parser) parseParam() (*ir.Node, bool) {
	loc := p.t.Mark()

	n := &ir.Node{
		Op:  ir.OpParam,
		Pos: p.t.Pos(),
	}

	name, ok := p.parseIdent()
	if !ok {
		p.markErr("expected identifier")
		p.t.Restore(loc)
		return nil, false
	}

	paramType, ok := p.parseType()
	if !ok {
		p.t.Restore(loc)
		return nil, false
	}
	n.List = []*ir.Node{name, paramType}

	return n, true
}

package parser

import (
	"github.com/chenota/acc/internal/diagnostic"
	"github.com/chenota/acc/internal/ir"
	"github.com/chenota/acc/internal/lexer"
	"github.com/chenota/acc/internal/types"
)

func (p *parser) parseType() (*ir.Node, bool) {
	loc := p.t.Mark()
	pos := p.t.Pos()

	t, err := p.typ()
	if err != nil {
		p.t.Restore(loc)
		p.markErrValue(err)
		return nil, false
	}

	return &ir.Node{
		Op:   ir.OpType,
		Pos:  pos,
		Type: t,
	}, true
}

func (p *parser) typ() (*types.Type, error) {
	tok, ok := p.t.Peek()
	if !ok {
		return nil, diagnostic.NewError(p.t.Pos(), "expected type")
	}

	switch tok.Kind {
	case lexer.KStar:
		p.t.Advance()
		subType, err := p.typ()
		if err != nil {
			return nil, err
		}
		return types.Pointer(subType), nil
	case lexer.KFunKw:
		return p.functionType()
	case lexer.KLParen:
		p.t.Advance()
		return p.parenType()
	case lexer.KIntKw:
		p.t.Advance()
		return types.Int(), nil
	case lexer.KInt8Kw:
		p.t.Advance()
		return types.Int8(), nil
	case lexer.KInt16Kw:
		p.t.Advance()
		return types.Int16(), nil
	case lexer.KInt32Kw:
		p.t.Advance()
		return types.Int32(), nil
	case lexer.KInt64Kw:
		p.t.Advance()
		return types.Int64(), nil
	case lexer.KUintKw:
		p.t.Advance()
		return types.Uint(), nil
	case lexer.KUint8Kw:
		p.t.Advance()
		return types.Uint8(), nil
	case lexer.KUint16Kw:
		p.t.Advance()
		return types.Uint16(), nil
	case lexer.KUint32Kw:
		p.t.Advance()
		return types.Uint32(), nil
	case lexer.KUint64Kw:
		p.t.Advance()
		return types.Uint64(), nil
	case lexer.KBoolKw:
		p.t.Advance()
		return types.Bool(), nil
	default:
		return nil, diagnostic.NewError(tok.Pos, "expected type")
	}
}

// parenType parses everything that follows an opening parenthesis in type position
func (p *parser) parenType() (*types.Type, error) {
	var elems []*types.Type
	var hasComma bool

	for {
		if _, ok := p.t.Expect(lexer.KRParen); ok {
			break
		}

		elem, err := p.typ()
		if err != nil {
			return nil, err
		}
		elems = append(elems, elem)

		// a comma allows another element type or a closing parenthesis
		if _, ok := p.t.Expect(lexer.KComma); ok {
			hasComma = true
			continue
		}

		if _, ok := p.t.Expect(lexer.KRParen); !ok {
			return nil, diagnostic.NewError(p.t.Pos(), "expected ',' or closing parenthesis ')' to match opening parenthesis")
		}
		break
	}

	if len(elems) == 0 {
		return types.Unit(), nil
	} else if len(elems) == 1 && !hasComma {
		return elems[0], nil
	} else {
		return types.Tuple(elems), nil
	}
}

func (p *parser) functionType() (*types.Type, error) {
	if _, ok := p.t.Expect(lexer.KFunKw); !ok {
		return nil, diagnostic.NewError(p.t.Pos(), "expected fun keyword in function type")
	}

	if _, ok := p.t.Expect(lexer.KLParen); !ok {
		return nil, diagnostic.NewError(p.t.Pos(), "expected opening parenthesis in function type")
	}

	var params []*types.Type
	for {
		if _, ok := p.t.Expect(lexer.KRParen); ok {
			break
		}

		param, err := p.typ()
		if err != nil {
			return nil, err
		}
		params = append(params, param)

		// a comma allows another parameter type or a closing parenthesis
		if _, ok := p.t.Expect(lexer.KComma); ok {
			continue
		}

		if _, ok := p.t.Expect(lexer.KRParen); !ok {
			return nil, diagnostic.NewError(p.t.Pos(), "expected ',' or closing parenthesis ')' to match opening parenthesis in function type")
		}
		break
	}

	if _, ok := p.t.Expect(lexer.KArrow); !ok {
		return types.Function(params, types.Unit()), nil
	}

	result, err := p.typ()
	if err != nil {
		return nil, err
	}

	return types.Function(params, result), nil
}

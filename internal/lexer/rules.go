package lexer

import "regexp"

const (
	KWhitespace TokenKind = iota
	KNewLines
	KFunKw
	KLBracket
	KRBracket
	KIntKw
	KReturnKw
	KSemicolon
	KInteger
	KIdentifier
	KLParen
	KRParen
	KArrow
	KComma
	KPlus
	KMinus
	KStar
	KDiv
	KLetKw
	KEqual
	KPlusEq
	KMinusEq
	KMulEq
	KDivEq
	KRef
	KDot
	KNilKw
	KRecKw
	KIfKw
	KElifKw
	KElseKw
	KLoopKw
	KBreakKw
	KContinueKw
	KTrueKw
	KFalseKw
	KBoolKw
	KOr
	KAnd
	KEqEq
	KNotEq
	KLess
	KLessEq
	KGreater
	KGreaterEq
	KNot
	KAndKw
	KInt8Kw
	KInt16Kw
	KInt32Kw
	KInt64Kw
	KUint8Kw
	KUint16Kw
	KUint32Kw
	KUint64Kw
	KUintKw
	KBitOr
	KBitXor
	KBitNot
	KShl
	KShr
	KBitAndEq
	KBitOrEq
	KBitXorEq
	KShlEq
	KShrEq
)

type tokenRule struct {
	kind    TokenKind
	pattern *regexp.Regexp
}

var rules = []tokenRule{
	{KFunKw, mustAnchor(`fun`)},
	{KIntKw, mustAnchor(`int`)},
	{KInt8Kw, mustAnchor(`int8`)},
	{KInt16Kw, mustAnchor(`int16`)},
	{KInt32Kw, mustAnchor(`int32`)},
	{KInt64Kw, mustAnchor(`int64`)},
	{KUintKw, mustAnchor(`uint`)},
	{KUint8Kw, mustAnchor(`uint8`)},
	{KUint16Kw, mustAnchor(`uint16`)},
	{KUint32Kw, mustAnchor(`uint32`)},
	{KUint64Kw, mustAnchor(`uint64`)},
	{KReturnKw, mustAnchor(`return`)},
	{KLetKw, mustAnchor(`let`)},
	{KNilKw, mustAnchor(`nil`)},
	{KRecKw, mustAnchor(`rec`)},
	{KAndKw, mustAnchor(`and`)},
	{KIfKw, mustAnchor(`if`)},
	{KElifKw, mustAnchor(`elif`)},
	{KElseKw, mustAnchor(`else`)},
	{KLoopKw, mustAnchor(`loop`)},
	{KBreakKw, mustAnchor(`break`)},
	{KContinueKw, mustAnchor(`continue`)},
	{KTrueKw, mustAnchor(`true`)},
	{KFalseKw, mustAnchor(`false`)},
	{KBoolKw, mustAnchor(`bool`)},
	{KArrow, mustAnchor(`->`)},
	{KPlusEq, mustAnchor(`\+=`)},
	{KMinusEq, mustAnchor(`-=`)},
	{KMulEq, mustAnchor(`\*=`)},
	{KDivEq, mustAnchor(`/=`)},
	{KBitAndEq, mustAnchor(`&=`)},
	{KBitOrEq, mustAnchor(`\|=`)},
	{KBitXorEq, mustAnchor(`\^=`)},
	{KShlEq, mustAnchor(`<<=`)},
	{KShrEq, mustAnchor(`>>=`)},
	{KOr, mustAnchor(`\|\|`)},
	{KAnd, mustAnchor(`&&`)},
	{KEqEq, mustAnchor(`==`)},
	{KNotEq, mustAnchor(`!=`)},
	{KLessEq, mustAnchor(`<=`)},
	{KGreaterEq, mustAnchor(`>=`)},
	{KShl, mustAnchor(`<<`)},
	{KShr, mustAnchor(`>>`)},
	{KLess, mustAnchor(`<`)},
	{KGreater, mustAnchor(`>`)},
	{KNot, mustAnchor(`!`)},
	{KLBracket, mustAnchor(`{`)},
	{KRBracket, mustAnchor(`}`)},
	{KLParen, mustAnchor(`\(`)},
	{KRParen, mustAnchor(`\)`)},
	{KPlus, mustAnchor(`\+`)},
	{KMinus, mustAnchor(`-`)},
	{KStar, mustAnchor(`\*`)},
	{KDiv, mustAnchor(`/`)},
	{KEqual, mustAnchor(`=`)},
	{KSemicolon, mustAnchor(`;`)},
	{KRef, mustAnchor(`&`)},
	{KBitOr, mustAnchor(`\|`)},
	{KBitXor, mustAnchor(`\^`)},
	{KBitNot, mustAnchor(`~`)},
	{KDot, mustAnchor(`\.`)},
	{KComma, mustAnchor(`,`)},
	{KInteger, mustAnchor(`[0-9]+(_[0-9]+)*`)},
	// accept uppercase prefixes here for a more clear error message
	// TODO: whenever I get around to improving error messages, maybe add one specifically for malformed prefixes
	{KInteger, mustAnchor(`0[xXbBoO][0-9a-zA-Z_]*`)},
	{KIdentifier, mustAnchor(`[a-zA-Z_][a-zA-Z0-9_]*`)},
	{KNewLines, mustAnchor(`\n+`)},
	{KWhitespace, mustAnchor(`[[:blank:]]+`)},
}

func mustAnchor(pattern string) *regexp.Regexp {
	return regexp.MustCompile("^" + pattern)
}

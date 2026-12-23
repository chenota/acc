package codegen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chenota/acc/internal/buildcfg"
	"github.com/chenota/acc/internal/lexer"
	"github.com/chenota/acc/internal/parser"
	"github.com/chenota/acc/internal/semantic"
	"github.com/chenota/acc/internal/ssa"
	"github.com/chenota/acc/internal/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodegen_PrologueEpilogue(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { return 0; }`)

	assertContainsSeq(t, asm, "pushq %rbp", "movq %rsp, %rbp", "popq %rbp", "ret")
}

func TestCodegen_Labels_ELF(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { return 0; }`)

	assert.Contains(t, asm, "\t.globl main\n")
	assert.Equal(t, []string{"main", ".Lmain.0", ".Lmain.ret"}, labels(asm))
}

func TestCodegen_Labels_MachO(t *testing.T) {
	asm := requireGeneratesAssemblyFor(t, buildcfg.OSDarwin, `fun main () -> int { return 0; }`)

	assert.Contains(t, asm, "\t.globl _main\n")
	assert.Equal(t, []string{"_main", "Lmain.0", "Lmain.ret"}, labels(asm))
}

func TestCodegen_ImmediateValue(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { return 0; }`)

	assert.Contains(t, instructions(asm), "movq $0, %rax")
}

func TestGenerateAssembly_Directives(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { return 0; }`)

	assert.True(t, strings.HasPrefix(asm, "\t.text\n\t.globl main\nmain:\n"))
}

func TestCodegen_Call_ArgsInRegisters(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun target (a int, b int, c int) -> int { return 0; }
		fun main () -> int { return target(1, 2, 3); }
	`)

	assertContainsSeq(t, asm, "movq $1, %rdi", "call target")
	assertContainsSeq(t, asm, "movq $2, %rsi", "call target")
	assertContainsSeq(t, asm, "movq $3, %rdx", "call target")
}

func TestCodegen_RedundantMoves(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun double (x int) -> int { return x * 2; }
		fun main () -> int { return double(4); }
	`)

	assertNoSelfMoves(t, asm)
}

func TestCodegen_Divide_TrapIsLaidOutAfterTheDivide(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun div (a int, b int) -> int { return a / b; }
		fun main () -> int { return div(7, 2); }
	`)

	stop := requireOnly(t, asm, "ud2")
	div := requireOnly(t, asm, "idivq")

	// a nonzero divisor runs straight on into the divide, and only a zero one jumps away to stop the program
	assertContainsSeq(t, asm, div, stop)
}

func TestCodegen_Divide_TrapIsLaidOutPastTheEpilogue(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (c bool, a int, b int) -> int { return if c { a * b } else { a / b }; }
		fun main () -> int { return f(true, 1, 2); }
	`)

	stop := requireOnly(t, asm, "ud2")
	div := requireOnly(t, asm, "idivq")
	mul := requireOnly(t, asm, "imulq")

	// both arms run on into the epilogue, and the trap waits past its ret where nothing falls into it
	assertContainsSeq(t, asm, div, mul, "ret", stop)
	assert.NotContains(t, instructions(asm), "jmp .Lf.ret", "the last return falls into the epilogue")
}

func TestCodegen_CalleeSavedSavedBeforeStackAdjust(t *testing.T) {
	// caller keeps `a` in a callee-saved register across a call that passes arguments on the stack.
	asm := requireGeneratesAssembly(t, `
		fun sink (x1 int, x2 int, x3 int, x4 int, x5 int, x6 int, x7 int, x8 int) -> int { return 0; }
		fun caller (a int) -> int { return sink(1, 2, 3, 4, 5, 6, 7, 8) + a; }
		fun main () -> int { return caller(0); }
	`)

	push := indexOfMatch(asm, `^pushq %(rbx|r12|r13|r14|r15)$`)
	sub := indexOfMatch(asm, `^subq \$\d+, %rsp$`)

	require.NotEqual(t, -1, push, "expected a callee-saved register to be pushed")
	require.NotEqual(t, -1, sub, "expected a stack pointer adjustment")
	assert.Less(t, push, sub, "callee-saved pushes must precede the stack adjustment")
}

func TestCodegen_LocalAddr_LeaqSlotIntoRegister(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let a = 10; let b = &a; return *b; }`)

	lea := operands(requireOnly(t, asm, "leaq"))
	require.Len(t, lea, 2)

	// the frame slot is the source and a register receives the address it forms
	assert.Regexp(t, `^-\d+\(%rbp\)$`, lea[0])
	assert.Regexp(t, `^`+quadRegister+`$`, lea[1])
}

func TestCodegen_AddressedLocal_LivesInFrameSlot(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let a = 10; let b = &a; return *b; }`)

	// taking a's address keeps it in memory, so the initializer is written to its slot
	assertContainsMatch(t, asm, `^movq \S+, -8\(%rbp\)$`)

	// and the prologue reserves room for the slot
	assertContainsMatch(t, asm, `^subq \$\d+, %rsp$`)
}

func TestCodegen_Deref_LoadsThroughAddressRegister(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let a = 10; let b = &a; return *b; }`)

	lea := operands(requireOnly(t, asm, "leaq"))
	require.Len(t, lea, 2)

	// the deref reads the memory the address register points at, not the register itself
	assertContainsMatch(t, asm, `^movq 0\(`+regexp.QuoteMeta(lea[1])+`\), \S+$`)
}

func TestCodegen_DerefAssignment_StoresThroughAddressRegister(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let a = 10; let b = &a; *b = 20; return a; }`)

	lea := operands(requireOnly(t, asm, "leaq"))
	require.Len(t, lea, 2)

	assertContainsMatch(t, asm, `^movq \S+, 0\(`+regexp.QuoteMeta(lea[1])+`\)$`)
}

func TestCodegen_DerefAssignOp_FormsAddressOnce(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let a = 10; let b = &a; *b += 5; return a; }`)

	// *b += 5 reads and writes through one address, so only one leaq is emitted
	lea := operands(requireOnly(t, asm, "leaq"))
	require.Len(t, lea, 2)

	assertContainsMatch(t, asm, `^movq 0\(`+regexp.QuoteMeta(lea[1])+`\), \S+$`)
	assertContainsMatch(t, asm, `^movq \S+, 0\(`+regexp.QuoteMeta(lea[1])+`\)$`)
}

func TestCodegen_EscapingLocal_CallsRuntimeAllocator(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun escape () -> *int { let a = 10; return &a; }
		fun main () -> int { let p = escape(); return *p; }
	`)

	// the allocator is an ordinary call to a symbol the C runtime defines
	assert.Contains(t, instructions(asm), "call acc_alloc")
}

func TestCodegen_Nil_ZeroesFullWidth(t *testing.T) {
	asm := requireGeneratesAssembly(t, `fun main () -> int { let p *int = nil; let a = 10; p = &a; return *p; }`)

	// a pointer is 8 bytes wide whatever it points at, so nil is zeroed with the quadword move
	assertContainsMatch(t, asm, `^movq \$0, `+quadRegister+`$`)
}

func TestCodegen_Comparison_ComparesAtOperandWidth(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		cmpOp string
		setOp string
	}{
		{name: "int", src: `fun f (a int, b int) -> bool { return a < b; }`, cmpOp: "cmpq", setOp: "setl"},
		{name: "pointer", src: `fun f (p *int) -> bool { return p == nil; }`, cmpOp: "cmpq", setOp: "sete"},
		{name: "bool", src: `fun f (a bool, b bool) -> bool { return a != b; }`, cmpOp: "cmpb", setOp: "setne"},
		{name: "less equal", src: `fun f (a int, b int) -> bool { return a <= b; }`, cmpOp: "cmpq", setOp: "setle"},
		{name: "greater", src: `fun f (a int, b int) -> bool { return a > b; }`, cmpOp: "cmpq", setOp: "setg"},
		{name: "greater equal", src: `fun f (a int, b int) -> bool { return a >= b; }`, cmpOp: "cmpq", setOp: "setge"},
		{name: "unsigned less", src: `fun f (a uint64, b uint64) -> bool { return a < b; }`, cmpOp: "cmpq", setOp: "setb"},
		{name: "unsigned less equal", src: `fun f (a uint64, b uint64) -> bool { return a <= b; }`, cmpOp: "cmpq", setOp: "setbe"},
		{name: "unsigned greater", src: `fun f (a uint64, b uint64) -> bool { return a > b; }`, cmpOp: "cmpq", setOp: "seta"},
		{name: "unsigned greater equal", src: `fun f (a uint64, b uint64) -> bool { return a >= b; }`, cmpOp: "cmpq", setOp: "setae"},
		{name: "uint32", src: `fun f (a uint32, b uint32) -> bool { return a < b; }`, cmpOp: "cmpl", setOp: "setb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			cmp := requireOnly(t, asm, tt.cmpOp)
			set := requireOnly(t, asm, tt.setOp)
			assertContainsSeq(t, asm, cmp, set)

			// whatever the operands' width, the result is a single byte
			result := operands(set)
			require.Len(t, result, 1)
			assert.Regexp(t, `^`+byteRegister+`$`, result[0])
		})
	}
}

func TestCodegen_Comparison_LeftOperandIsDest(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (a int, b int) -> bool { return a < b; }
		fun main () -> int { return 0; }
	`)

	// AT&T cmp computes dest - src, so setl reads a < b only when a is the destination; with nothing else live, each
	// parameter is compared right where it arrived (a in edi, b in esi)
	assert.Contains(t, instructions(asm), "cmpq %rsi, %rdi")
}

func TestCodegen_BoolLiteral_MovesByteImmediate(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f () -> bool { return true; }
		fun main () -> int { return 0; }
	`)

	assertContainsMatch(t, asm, `^movb \$1, `+byteRegister+`$`)
}

func TestCodegen_Not_FlipsLowBit(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (a bool) -> bool { return !a; }
		fun main () -> int { return 0; }
	`)

	assert.Regexp(t, `^xorb \$1, `+byteRegister+`$`, requireOnly(t, asm, "xorb"))
}

func TestCodegen_Conditional_TestsConditionByte(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (c bool) -> int { if c { 1 } else { 2 } }
		fun main () -> int { return 0; }
	`)

	// a bool is a single byte, tested against itself to set the zero flag
	test := requireOnly(t, asm, "testb")
	ops := operands(test)
	require.Len(t, ops, 2)
	assert.Regexp(t, `^`+byteRegister+`$`, ops[0])
	assert.Equal(t, ops[0], ops[1])

	insts := instructions(asm)
	i := slices.Index(insts, test)
	require.Less(t, i+1, len(insts))
	assert.Contains(t, []string{"je", "jne"}, mnemonic(insts[i+1]), "the test feeds a conditional jump")
}

func TestCodegen_Conditional_NegatedBoolSkipsTheNot(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (c bool) -> int { if !c { 1 } else { 2 } }
		fun main () -> int { return 0; }
	`)

	// the branch tests c itself rather than flipping c first
	assert.Empty(t, withMnemonic(asm, "xorb"))
	insts := instructions(asm)
	i := slices.Index(insts, requireOnly(t, asm, "testb"))
	require.Less(t, i+1, len(insts))
	assert.Contains(t, []string{"je", "jne"}, mnemonic(insts[i+1]), "the test feeds a conditional jump")
}

func TestCodegen_ARM64_Conditional_NegatedBoolSkipsTheNot(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun f (c bool) -> int { if !c { 1 } else { 2 } }
		fun main () -> int { return 0; }
	`)

	// the branch reads c straight from its register, rather than flipping c first
	assert.Empty(t, withMnemonic(asm, "eor"))
	branches := append(withMnemonic(asm, "cbz"), withMnemonic(asm, "cbnz")...)
	require.Len(t, branches, 1)
	assert.Regexp(t, `^cbn?z w\d+, `, branches[0])
}

func TestCodegen_Conditional_ComparisonJumpsOnFlags(t *testing.T) {
	tests := []struct {
		op   string
		jump string
	}{
		{op: "==", jump: "je"},
		{op: "!=", jump: "jne"},
		{op: "<", jump: "jl"},
		{op: "<=", jump: "jle"},
		{op: ">", jump: "jg"},
		{op: ">=", jump: "jge"},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, fmt.Sprintf(`
				fun f (a int, b int) -> int { if a %s b { 1 } else { 2 } }
				fun main () -> int { return 0; }
			`, tt.op))

			// the jump reads the compare's flags straight away, rather than a bool set out of them
			insts := instructions(asm)
			i := slices.Index(insts, requireOnly(t, asm, "cmpq"))
			require.Less(t, i+1, len(insts))
			assert.Equal(t, tt.jump, mnemonic(insts[i+1]))
		})
	}
}

func TestCodegen_Conditional_UnsignedComparisonJumpsOnFlags(t *testing.T) {
	tests := []struct {
		op   string
		jump string
	}{
		{op: "<", jump: "jb"},
		{op: "<=", jump: "jbe"},
		{op: ">", jump: "ja"},
		{op: ">=", jump: "jae"},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, fmt.Sprintf(`
				fun f (a uint64, b uint64) -> int { if a %s b { 1 } else { 2 } }
				fun main () -> int { return 0; }
			`, tt.op))

			insts := instructions(asm)
			i := slices.Index(insts, requireOnly(t, asm, "cmpq"))
			require.Less(t, i+1, len(insts))
			assert.Equal(t, tt.jump, mnemonic(insts[i+1]))
		})
	}
}

func TestCodegen_UnsignedDivide_ZeroesHighHalf(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun div (a uint64, b uint64) -> uint64 { return a / b; }
		fun main () -> int { return 0; }
	`)

	// div divides rdx:rax, so an unsigned dividend's high half is zero rather than its sign
	div := requireOnly(t, asm, "divq")
	assertContainsSeq(t, asm, "xorl %edx, %edx", div)
	assert.Empty(t, withMnemonic(asm, "cqo"))
	assert.Empty(t, withMnemonic(asm, "idivq"))
}

func TestCodegen_NarrowMultiply_MultipliesLongs(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun mul (a int8, b int8) -> int8 { a * b }
		fun main () -> int { return 0; }
	`)

	// imul has no two-operand byte form, and the low byte of a long product is the same
	assert.Regexp(t, `^imull %\w+, %\w+$`, requireOnly(t, asm, "imull"))
	assert.Empty(t, withMnemonic(asm, "imulb"))
}

func TestCodegen_Bitwise_RunsAtOperandWidth(t *testing.T) {
	tests := []struct {
		name string
		src  string
		op   string
		want string
	}{
		{name: "and", src: `fun f (a int, b int) -> int { a & b }`, op: "andq", want: `^andq %rsi, %\w+$`},
		{name: "or", src: `fun f (a int, b int) -> int { a | b }`, op: "orq", want: `^orq %rsi, %\w+$`},
		{name: "xor", src: `fun f (a int, b int) -> int { a ^ b }`, op: "xorq", want: `^xorq %rsi, %\w+$`},
		{name: "not", src: `fun f (a int) -> int { ~a }`, op: "notq", want: `^notq %\w+$`},
		{name: "narrow and", src: `fun f (a int8, b int8) -> int8 { a & b }`, op: "andb", want: `^andb %sil, %\w+$`},
		{name: "narrow not", src: `fun f (a uint16) -> uint16 { ~a }`, op: "notw", want: `^notw %\w+$`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			assert.Regexp(t, tt.want, requireOnly(t, asm, tt.op))
		})
	}
}

func TestCodegen_Shift_CountInCL(t *testing.T) {
	tests := []struct {
		name string
		src  string
		op   string
	}{
		{name: "left", src: `fun f (a int, n uint) -> int { a << n }`, op: "shlq"},
		{name: "signed right", src: `fun f (a int32, n uint) -> int32 { a >> n }`, op: "sarl"},
		{name: "unsigned right", src: `fun f (a uint8, n uint8) -> uint8 { a >> n }`, op: "shrb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			// the count is a byte register whatever its own width, while the value shifts at its own
			assert.Regexp(t, `^`+tt.op+` %cl, %\w+$`, requireOnly(t, asm, tt.op))
		})
	}
}

func TestCodegen_Shift_ConstantCountIsImmediate(t *testing.T) {
	tests := []struct {
		name string
		src  string
		op   string
		want string
	}{
		{name: "left", src: `fun f (a int) -> int { a << 3 }`, op: "shlq", want: `^shlq \$3, %\w+$`},
		{name: "signed right", src: `fun f (a int32) -> int32 { a >> 4 }`, op: "sarl", want: `^sarl \$4, %\w+$`},
		{name: "unsigned right", src: `fun f (a uint8) -> uint8 { a >> 5 }`, op: "shrb", want: `^shrb \$5, %\w+$`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			assert.Regexp(t, tt.want, requireOnly(t, asm, tt.op))
		})
	}
}

func TestCodegen_NarrowDivide_ExtendsIntoALongDivide(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		extend string
		div    string
	}{
		{name: "signed", src: `fun div (a int8, b int8) -> int8 { a / b }`, extend: "movsbl", div: "idivl"},
		{name: "unsigned", src: `fun div (a uint16, b uint16) -> uint16 { a / b }`, extend: "movzwl", div: "divl"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			// both the dividend and the divisor fill a long before a long divide
			div := requireOnly(t, asm, tt.div)
			extends := withMnemonic(asm, tt.extend)
			require.Len(t, extends, 2)
			assertContainsSeq(t, asm, extends[0], extends[1], div)
		})
	}
}

func TestCodegen_WideningCast_ExtendsFromTheSourceWidth(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{name: "signed byte", src: `fun f (a int8) -> int64 { (int64) a }`, want: "movsbq %dil, %rax"},
		{name: "unsigned byte", src: `fun f (a uint8) -> uint16 { (uint16) a }`, want: "movzbw %dil, %ax"},
		{name: "signed halfword to unsigned", src: `fun f (a int16) -> uint32 { (uint32) a }`, want: "movswl %di, %eax"},
		{name: "unsigned halfword", src: `fun f (a uint16) -> uint64 { (uint64) a }`, want: "movzwq %di, %rax"},
		{name: "signed long", src: `fun f (a int32) -> int64 { (int64) a }`, want: "movslq %edi, %rax"},
		// nothing zero-extends a long, since a long move already clears the upper half
		{name: "unsigned long", src: `fun f (a uint32) -> uint64 { (uint64) a }`, want: "movl %edi, %eax"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesAssembly(t, tt.src+` fun main () -> int { return 0; }`)

			assert.Contains(t, instructions(asm), tt.want)
		})
	}
}

func TestCodegen_Jumps_TargetLabelsDefinedOnce(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (n int) -> int { if n < 0 { return 1; }; if n == 0 { 2 } elif n == 1 { 3 } else { 4 } }
		fun g (c bool) -> int { if c { 4 } else { 5 } }
		fun main () -> int { f(0) + g(true) }
	`)

	// block ids restart in every function, so this catches labels that aren't scoped to theirs
	defined := make(map[string]int)
	for _, l := range labels(asm) {
		defined[l] += 1
	}
	for l, n := range defined {
		assert.Equal(t, 1, n, "label %s is defined more than once", l)
	}

	lines := strings.Split(asm, "\n")
	for i, line := range lines {
		inst, ok := strings.CutPrefix(line, "\t")
		if !ok || !strings.HasPrefix(mnemonic(inst), "j") {
			continue
		}
		ops := operands(inst)
		require.Len(t, ops, 1, "%s has no label to jump to", inst)
		assert.Contains(t, defined, ops[0], "%s jumps to an undefined label", inst)
		// the text always ends in a newline, so a jump is never the last line
		assert.NotEqual(t, ops[0]+":", lines[i+1], "%s jumps to the very next instruction", inst)
	}
}

func TestCodegen_ReturnBlocks_ShareOneEpilogue(t *testing.T) {
	asm := requireGeneratesAssembly(t, `
		fun f (c bool) -> int { if c { return 1; } else { return 2; } }
		fun main () -> int { return 0; }
	`)

	// one ret per function, which the return block laid out last falls into and the other jumps to
	assert.Len(t, withMnemonic(asm, "ret"), 2)
	assert.Equal(t, "jmp .Lf.ret", requireOnly(t, asm, "jmp"))
}

func TestCodegen_ARM64_PrologueEpilogue(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { return 0; }`)

	assertContainsSeq(t, asm, "stp x29, x30, [sp, #-16]!", "mov x29, sp", "mov sp, x29", "ldp x29, x30, [sp], #16", "ret")
}

func TestCodegen_ARM64_Labels(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { return 0; }`)

	assert.True(t, strings.HasPrefix(asm, "\t.text\n\t.globl main\nmain:\n"))
	assert.Equal(t, []string{"main", ".Lmain.0", ".Lmain.ret"}, labels(asm))
}

func TestCodegen_ARM64_ResultInX0(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { return 42; }`)

	assert.Contains(t, instructions(asm), "movz x0, #42")
}

func TestCodegen_ARM64_WideConstant_BuiltInPieces(t *testing.T) {
	// 70000 is 0x11170, too wide for one 16-bit immediate
	asm := requireGeneratesARM64(t, `fun main () -> int { return 70000; }`)

	assertContainsSeq(t, asm, "movz x0, #4464", "movk x0, #1, lsl #16")
}

func TestCodegen_ARM64_NegativeConstant_BuiltFromOnes(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { return -1; }`)

	assert.Contains(t, instructions(asm), "movn x0, #0")
}

func TestCodegen_ARM64_Arithmetic_ThreeRegisterWord(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{name: "add", src: `fun f (a int, b int) -> int { return a + b; }`, want: "add x0, x0, x1"},
		{name: "subtract", src: `fun f (a int, b int) -> int { return a - b; }`, want: "sub x0, x0, x1"},
		{name: "multiply", src: `fun f (a int, b int) -> int { return a * b; }`, want: "mul x0, x0, x1"},
		{name: "bitwise and", src: `fun f (a int, b int) -> int { return a & b; }`, want: "and x0, x0, x1"},
		{name: "bitwise or", src: `fun f (a int, b int) -> int { return a | b; }`, want: "orr x0, x0, x1"},
		{name: "bitwise xor", src: `fun f (a int, b int) -> int { return a ^ b; }`, want: "eor x0, x0, x1"},
		{name: "shift left", src: `fun f (a int, b uint) -> int { return a << b; }`, want: "lsl x0, x0, x1"},
		{name: "shift right", src: `fun f (a int, b uint) -> int { return a >> b; }`, want: "asr x0, x0, x1"},
		{name: "unsigned shift right", src: `fun f (a uint, b uint) -> uint { return a >> b; }`, want: "lsr x0, x0, x1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			// with nothing else live, the parameters are read where they arrived (a in x0, b in x1), left operand first
			assert.Contains(t, instructions(asm), tt.want)
		})
	}
}

func TestCodegen_ARM64_Divide_TrapIsLaidOutAfterTheDivide(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun div (a int, b int) -> int { return a / b; }
		fun main () -> int { return 0; }
	`)

	stop := requireOnly(t, asm, "brk")
	div := requireOnly(t, asm, "sdiv")

	assert.Regexp(t, `^sdiv x\d+, x0, x\d+$`, div, "the dividend is the first source")
	// a nonzero divisor runs straight on into the divide, and only a zero one jumps away to stop the program
	assertContainsSeq(t, asm, div, stop)
}

func TestCodegen_ARM64_UnsignedDivide(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun div (a uint64, b uint64) -> uint64 { return a / b; }
		fun main () -> int { return 0; }
	`)

	div := requireOnly(t, asm, "udiv")
	assert.Regexp(t, `^udiv x\d+, x0, x\d+$`, div, "the dividend is the first source")
	assert.Empty(t, withMnemonic(asm, "sdiv"))
}

func TestCodegen_ARM64_NarrowDivide_ExtendsItsOperands(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		extend string
		div    string
	}{
		{name: "signed", src: `fun div (a int8, b int8) -> int8 { a / b }`, extend: "sxtb", div: "sdiv"},
		{name: "unsigned", src: `fun div (a uint8, b uint8) -> uint8 { a / b }`, extend: "uxtb", div: "udiv"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			// the dividend arrives in w0 and fills it before the divide reads it
			div := requireOnly(t, asm, tt.div)
			assert.Regexp(t, `^`+tt.div+` w\d+, w0, w\d+$`, div)
			assertContainsSeq(t, asm, tt.extend+" w0, w0", div)
		})
	}
}

func TestCodegen_ARM64_NarrowShiftRight_ExtendsOnlyItsValue(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{name: "signed", src: `fun f (a int8, n uint8) -> int8 { a >> n }`, want: []string{"sxtb w0, w0", "and w1, w1, #7", "asr w0, w0, w1"}},
		{name: "unsigned", src: `fun f (a uint16, n uint8) -> uint16 { a >> n }`, want: []string{"uxth w0, w0", "and w1, w1, #15", "lsr w0, w0, w1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			assertContainsSeq(t, asm, tt.want...)
			assert.Empty(t, withMnemonic(asm, "uxtb"), "the count's upper bits are masked off anyway")
		})
	}
}

func TestCodegen_ARM64_Shift_ConstantCountIsImmediate(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{name: "left", src: `fun f (a int) -> int { a << 3 }`, want: "lsl x0, x0, #3"},
		{name: "signed right", src: `fun f (a int32) -> int32 { a >> 4 }`, want: "asr w0, w0, #4"},
		{name: "unsigned right", src: `fun f (a uint8) -> uint8 { a >> 5 }`, want: "lsr w0, w0, #5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			assert.Contains(t, instructions(asm), tt.want)
		})
	}
}

func TestCodegen_ARM64_NarrowComparison_ExtendsItsOperands(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		extend string
		cset   string
	}{
		{name: "signed", src: `fun f (a int16, b int16) -> bool { a < b }`, extend: "sxth", cset: "cset w0, lt"},
		{name: "unsigned", src: `fun f (a uint8, b uint8) -> bool { a < b }`, extend: "uxtb", cset: "cset w0, lo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			// each operand fills its word where it arrived before the word compare
			assertContainsSeq(t, asm, tt.extend+" w0, w0", "cmp w0, w1", tt.cset)
			assertContainsSeq(t, asm, tt.extend+" w1, w1", "cmp w0, w1", tt.cset)
		})
	}
}

func TestCodegen_ARM64_WideningCast_ExtendsFromTheSourceWidth(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{name: "signed byte", src: `fun f (a int8) -> int64 { (int64) a }`, want: "sxtb x0, w0"},
		// zero-extensions only come in word form, which clears the upper half anyway
		{name: "unsigned byte", src: `fun f (a uint8) -> uint64 { (uint64) a }`, want: "uxtb w0, w0"},
		{name: "signed halfword to unsigned", src: `fun f (a int16) -> uint32 { (uint32) a }`, want: "sxth w0, w0"},
		{name: "unsigned halfword", src: `fun f (a uint16) -> int64 { (int64) a }`, want: "uxth w0, w0"},
		{name: "signed word", src: `fun f (a int32) -> int64 { (int64) a }`, want: "sxtw x0, w0"},
		// a word move onto its own register still clears the upper half, so it has to survive move elimination
		{name: "unsigned word", src: `fun f (a uint32) -> uint64 { (uint64) a }`, want: "mov w0, w0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			assert.Contains(t, instructions(asm), tt.want)
		})
	}
}

func TestCodegen_ARM64_Call_BranchesWithLink(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun target (a int) -> int { return a; }
		fun main () -> int { return target(1); }
	`)

	// the argument goes in the first argument register before the call
	assertContainsSeq(t, asm, "movz x0, #1", "bl target")
}

func TestCodegen_ARM64_Negate_IntoWordRegister(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun f (a int) -> int { return -a; }
		fun main () -> int { return 0; }
	`)

	// a arrives in x0, which is also where the result leaves from
	assert.Contains(t, instructions(asm), "neg x0, x0")
}

func TestCodegen_ARM64_BitNot_IntoWordRegister(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun f (a int) -> int { return ~a; }
		fun main () -> int { return 0; }
	`)

	// a arrives in x0, which is also where the result leaves from
	assert.Contains(t, instructions(asm), "mvn x0, x0")
}

func TestCodegen_ARM64_Conditional_ComparisonBranchesOnFlags(t *testing.T) {
	tests := []struct {
		op     string
		branch string
	}{
		{op: "==", branch: "b.eq"},
		{op: "!=", branch: "b.ne"},
		{op: "<", branch: "b.lt"},
		{op: "<=", branch: "b.le"},
		{op: ">", branch: "b.gt"},
		{op: ">=", branch: "b.ge"},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			asm := requireGeneratesARM64(t, fmt.Sprintf(`
				fun f (a int, b int) -> int { if a %s b { 1 } else { 2 } }
				fun main () -> int { return 0; }
			`, tt.op))

			// the branch reads the compare's flags straight away, rather than a bool set out of them
			insts := instructions(asm)
			i := slices.Index(insts, requireOnly(t, asm, "cmp"))
			require.Less(t, i+1, len(insts))
			assert.Equal(t, tt.branch, mnemonic(insts[i+1]))
		})
	}
}

func TestCodegen_ARM64_Conditional_UnsignedComparisonBranchesOnFlags(t *testing.T) {
	tests := []struct {
		op     string
		branch string
	}{
		{op: "<", branch: "b.lo"},
		{op: "<=", branch: "b.ls"},
		{op: ">", branch: "b.hi"},
		{op: ">=", branch: "b.hs"},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			asm := requireGeneratesARM64(t, fmt.Sprintf(`
				fun f (a uint64, b uint64) -> int { if a %s b { 1 } else { 2 } }
				fun main () -> int { return 0; }
			`, tt.op))

			insts := instructions(asm)
			i := slices.Index(insts, requireOnly(t, asm, "cmp"))
			require.Less(t, i+1, len(insts))
			assert.Equal(t, tt.branch, mnemonic(insts[i+1]))
		})
	}
}

func TestCodegen_ARM64_Comparison_ComparesAtOperandWidth(t *testing.T) {
	tests := []struct {
		name string
		src  string
		cmp  string
		cset string
	}{
		{name: "int", src: `fun f (a int, b int) -> bool { return a < b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, lt"},
		{name: "pointer", src: `fun f (p *int) -> bool { return p == nil; }`, cmp: `^cmp x0, x\d+$`, cset: "cset w0, eq"},
		{name: "bool", src: `fun f (a bool, b bool) -> bool { return a != b; }`, cmp: `^cmp w0, w1$`, cset: "cset w0, ne"},
		{name: "less equal", src: `fun f (a int, b int) -> bool { return a <= b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, le"},
		{name: "greater", src: `fun f (a int, b int) -> bool { return a > b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, gt"},
		{name: "greater equal", src: `fun f (a int, b int) -> bool { return a >= b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, ge"},
		{name: "unsigned less", src: `fun f (a uint64, b uint64) -> bool { return a < b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, lo"},
		{name: "unsigned less equal", src: `fun f (a uint64, b uint64) -> bool { return a <= b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, ls"},
		{name: "unsigned greater", src: `fun f (a uint64, b uint64) -> bool { return a > b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, hi"},
		{name: "unsigned greater equal", src: `fun f (a uint64, b uint64) -> bool { return a >= b; }`, cmp: `^cmp x0, x1$`, cset: "cset w0, hs"},
		{name: "uint32", src: `fun f (a uint32, b uint32) -> bool { return a < b; }`, cmp: `^cmp w0, w1$`, cset: "cset w0, lo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			// the left operand comes first, at its own width, while the result is always a word
			cmp := requireOnly(t, asm, "cmp")
			assert.Regexp(t, tt.cmp, cmp)
			assertContainsSeq(t, asm, cmp, tt.cset)
		})
	}
}

func TestCodegen_ARM64_LocalAddr_StepsBackFromFramePointer(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { let a = 10; let b = &a; return *b; }`)

	// slots sit below the frame record, so their addresses are the frame pointer minus an offset
	assertContainsMatch(t, asm, `^sub x\d+, x29, #\d+$`)
}

func TestCodegen_ARM64_Deref_LoadsThroughAddressRegister(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { let a = 10; let b = &a; return *b; }`)

	addr := requireLocalAddrRegister(t, asm)

	assertContainsMatch(t, asm, `^ldr x\d+, \[`+addr+`\]$`)
}

func TestCodegen_ARM64_DerefAssignment_StoresThroughAddressRegister(t *testing.T) {
	asm := requireGeneratesARM64(t, `fun main () -> int { let a = 10; let b = &a; *b = 20; return a; }`)

	addr := requireLocalAddrRegister(t, asm)

	assertContainsMatch(t, asm, `^str x\d+, \[`+addr+`\]$`)
}

func TestCodegen_ARM64_Field_ReachedAtOffsetFromPointer(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{name: "load", src: `fun f (p *(int, int, int)) -> int { return (*p).2; }`, want: "ldr x0, [x0, #16]"},
		{name: "store", src: `fun f (p *(int, int, int), v int) -> int { (*p).2 = v; return 0; }`, want: "str x1, [x0, #16]"},
		{name: "address", src: `fun f (p *(int, int, int)) -> *int { return &(*p).2; }`, want: "add x0, x0, #16"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64(t, tt.src+` fun main () -> int { return 0; }`)

			// the third int is 16 bytes past the pointer, which arrives in x0
			assert.Contains(t, instructions(asm), tt.want)
		})
	}
}

func TestCodegen_ARM64_WideFrame_AdjustsThroughRegister(t *testing.T) {
	// 1100 ints take up more of the frame than an add or sub immediate can reach
	asm := requireGeneratesARM64(t, `
		fun main () -> int { let t = (`+strings.Repeat("0, ", 1099)+`0); let p = &t; return (*p).0; }
	`)

	assertContainsMatch(t, asm, `^sub sp, sp, x\d+$`)
}

func TestCodegen_ARM64_WideFieldOffset_AddsThroughRegister(t *testing.T) {
	// the last of 1100 ints is further from the pointer than an add immediate can reach
	asm := requireGeneratesARM64(t, `
		fun f (p *(`+strings.Repeat("int, ", 1099)+`int)) -> *int { return &(*p).1099; }
		fun main () -> int { return 0; }
	`)

	assertContainsMatch(t, asm, `^add x0, x0, x\d+$`)
}

func TestCodegen_ARM64_FuncAddr_PageThenOffset(t *testing.T) {
	tests := []struct {
		name string
		os   buildcfg.OS
		page string
		off  string
	}{
		{name: "ELF", os: buildcfg.OSLinux, page: "adrp x0, g", off: "add x0, x0, :lo12:g"},
		{name: "Mach-O", os: buildcfg.OSDarwin, page: "adrp x0, _g@PAGE", off: "add x0, x0, _g@PAGEOFF"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := requireGeneratesARM64For(t, tt.os, `
				fun g () -> int { return 1; }
				fun f () -> fun () -> int { return g; }
				fun main () -> int { return 0; }
			`)

			// the page and the offset into it are each a relocation, which each object format spells its own way
			assertContainsSeq(t, asm, tt.page, tt.off)
		})
	}
}

func TestCodegen_ARM64_ClosureCall_BranchesThroughCodePointer(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun g () -> int { return 1; }
		fun run (h fun () -> int) -> int { return h(); }
		fun main () -> int { return run(g); }
	`)

	// run can't know what h is, and h's code pointer arrives as its first argument leaf
	assert.Equal(t, []string{"x0"}, operands(requireOnly(t, asm, "blr")))
}

func TestCodegen_ARM64_Not_FlipsLowBit(t *testing.T) {
	asm := requireGeneratesARM64(t, `
		fun f (a bool) -> bool { return !a; }
		fun main () -> int { return 0; }
	`)

	assert.Contains(t, instructions(asm), "eor w0, w0, #1")
}

func TestX64Inst_String(t *testing.T) {
	tests := []struct {
		name string
		inst X64Inst
		want string
	}{
		{name: "no operands", inst: X64Inst{Op: X64RET}, want: "ret"},
		{name: "dest only", inst: X64Inst{Op: X64NEG, Size: 4, Dst: x64Reg(target.RegA)}, want: "negl %eax"},
		{name: "immediate to register", inst: X64Inst{Op: X64MOV, Size: 8, Src: x64Imm(10), Dst: x64Reg(target.Reg10)}, want: "movq $10, %r10"},
		{name: "numbered register byte", inst: X64Inst{Op: X64MOV, Size: 1, Src: x64Imm(1), Dst: x64Reg(target.Reg9)}, want: "movb $1, %r9b"},
		{name: "numbered register long", inst: X64Inst{Op: X64ADD, Size: 4, Src: x64Reg(target.Reg8), Dst: x64Reg(target.RegSI)}, want: "addl %r8d, %esi"},
		{name: "memory base is full width", inst: X64Inst{Op: X64MOV, Size: 4, Src: x64Reg(target.RegA), Dst: X64Operand{Kind: X64Mem, Reg: target.RegSP, Offset: 16}}, want: "movl %eax, 16(%rsp)"},
		{name: "setcc has no suffix", inst: X64Inst{Op: X64SETL, Size: 1, Dst: x64Reg(target.RegD)}, want: "setl %dl"},
		{name: "sign extend long", inst: X64Inst{Op: X64SignExtendA, Size: 4}, want: "cdq"},
		{name: "sign extend quad", inst: X64Inst{Op: X64SignExtendA, Size: 8}, want: "cqo"},
		{name: "register with its own width", inst: X64Inst{Op: X64MOV, Size: 8, Src: X64Operand{Kind: X64Reg, Reg: target.RegSI, Size: 4}, Dst: x64Reg(target.RegA)}, want: "movq %esi, %rax"},
		{name: "sign-extending move names both widths", inst: X64Inst{Op: X64MOVSX, Size: 4, Src: X64Operand{Kind: X64Reg, Reg: target.RegSI, Size: 1}, Dst: x64Reg(target.RegA)}, want: "movsbl %sil, %eax"},
		{name: "sign-extending move of a long", inst: X64Inst{Op: X64MOVSX, Size: 8, Src: X64Operand{Kind: X64Reg, Reg: target.Reg8, Size: 4}, Dst: x64Reg(target.RegC)}, want: "movslq %r8d, %rcx"},
		{name: "zero-extending move names both widths", inst: X64Inst{Op: X64MOVZX, Size: 8, Src: X64Operand{Kind: X64Reg, Reg: target.RegDI, Size: 2}, Dst: x64Reg(target.Reg9)}, want: "movzwq %di, %r9"},
		{name: "zero-extending move of a long is a long move", inst: X64Inst{Op: X64MOVLQZX, Size: 4, Src: x64Reg(target.RegSI), Dst: x64Reg(target.RegA)}, want: "movl %esi, %eax"},
		{name: "jump to label", inst: X64Inst{Op: X64JMP, Dst: x64Sym(".Lmain.ret")}, want: "jmp .Lmain.ret"},
		{name: "conditional jump", inst: X64Inst{Op: X64JGE, Dst: x64Sym(".Lf.2")}, want: "jge .Lf.2"},
		{name: "indirect call", inst: X64Inst{Op: X64CALL, Dst: X64Operand{Kind: X64Indirect, Reg: target.Reg11}}, want: "call *%r11"},
		{name: "rip relative", inst: X64Inst{Op: X64LEA, Size: 8, Src: X64Operand{Kind: X64RipRel, Sym: "f"}, Dst: x64Reg(target.RegC)}, want: "leaq f(%rip), %rcx"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.inst.String())
		})
	}
}

func TestARM64Inst_String(t *testing.T) {
	tests := []struct {
		name string
		inst ARM64Inst
		want string
	}{
		{name: "no operands", inst: ARM64Inst{Op: ARM64RET}, want: "ret"},
		{name: "word register", inst: ARM64Inst{Op: ARM64MOV, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX0), arm64Reg(target.RegX19)}}, want: "mov w0, w19"},
		{name: "stack pointer", inst: ARM64Inst{Op: ARM64SUB, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegXSP), arm64Reg(target.RegXSP), arm64Imm(32)}}, want: "sub sp, sp, #32"},
		{name: "shifted immediate", inst: ARM64Inst{Op: ARM64MOVK, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX3), arm64ShiftedImm(1, 16)}}, want: "movk w3, #1, lsl #16"},
		{name: "memory base is full width", inst: ARM64Inst{Op: ARM64LDR, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX1), {Kind: ARM64Mem, Reg: target.RegX29, Offset: -12}}}, want: "ldr w1, [x29, #-12]"},
		{name: "byte store", inst: ARM64Inst{Op: ARM64STR, Size: 1, Args: [3]ARM64Operand{arm64Reg(target.RegX2), {Kind: ARM64Mem, Reg: target.RegX16}}}, want: "strb w2, [x16]"},
		{name: "pre-index", inst: ARM64Inst{Op: ARM64STP, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX29), arm64Reg(target.RegX30), {Kind: ARM64PreIdx, Reg: target.RegXSP, Offset: -16}}}, want: "stp x29, x30, [sp, #-16]!"},
		{name: "post-index", inst: ARM64Inst{Op: ARM64LDP, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX29), arm64Reg(target.RegX30), {Kind: ARM64PostIdx, Reg: target.RegXSP, Offset: 16}}}, want: "ldp x29, x30, [sp], #16"},
		{name: "branch to label", inst: ARM64Inst{Op: ARM64B, Args: [3]ARM64Operand{arm64Sym(".Lmain.ret")}}, want: "b .Lmain.ret"},
		{name: "three registers", inst: ARM64Inst{Op: ARM64SDIV, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX2), arm64Reg(target.RegX0), arm64Reg(target.RegX1)}}, want: "sdiv w2, w0, w1"},
		{name: "byte sign extension", inst: ARM64Inst{Op: ARM64SXTB, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX2), arm64Reg(target.RegX0)}}, want: "sxtb w2, w0"},
		{name: "register with its own width", inst: ARM64Inst{Op: ARM64SXTH, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX2), {Kind: ARM64Reg, Reg: target.RegX0, Size: 4}}}, want: "sxth x2, w0"},
		{name: "halfword zero extension", inst: ARM64Inst{Op: ARM64UXTH, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX4), arm64Reg(target.RegX4)}}, want: "uxth w4, w4"},
		{name: "word sign extension", inst: ARM64Inst{Op: ARM64SXTW, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX3), {Kind: ARM64Reg, Reg: target.RegX1, Size: 4}}}, want: "sxtw x3, w1"},
		{name: "word zero extension is a word move", inst: ARM64Inst{Op: ARM64UXTW, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX3), arm64Reg(target.RegX1)}}, want: "mov w3, w1"},
		{name: "trap", inst: ARM64Inst{Op: ARM64BRK, Args: [3]ARM64Operand{arm64Imm(0)}}, want: "brk #0"},
		{name: "condition", inst: ARM64Inst{Op: ARM64CSET, Size: 4, Args: [3]ARM64Operand{arm64Reg(target.RegX5), arm64Cond(ARM64GE)}}, want: "cset w5, ge"},
		{name: "conditional branch", inst: ARM64Inst{Op: ARM64Bcc, Args: [3]ARM64Operand{arm64Cond(ARM64LE), arm64Sym(".Lf.2")}}, want: "b.le .Lf.2"},
		{name: "branch with link", inst: ARM64Inst{Op: ARM64BL, Args: [3]ARM64Operand{arm64Sym("f")}}, want: "bl f"},
		{name: "indirect branch with link", inst: ARM64Inst{Op: ARM64BLR, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX9)}}, want: "blr x9"},
		{name: "ELF page", inst: ARM64Inst{Op: ARM64ADRP, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX1), arm64Reloc("f", ARM64RelocELFPage)}}, want: "adrp x1, f"},
		{name: "ELF page offset", inst: ARM64Inst{Op: ARM64ADD, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX1), arm64Reg(target.RegX1), arm64Reloc("f", ARM64RelocELFPageOff)}}, want: "add x1, x1, :lo12:f"},
		{name: "Mach-O page", inst: ARM64Inst{Op: ARM64ADRP, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX1), arm64Reloc("_f", ARM64RelocMachOPage)}}, want: "adrp x1, _f@PAGE"},
		{name: "Mach-O page offset", inst: ARM64Inst{Op: ARM64ADD, Size: 8, Args: [3]ARM64Operand{arm64Reg(target.RegX1), arm64Reg(target.RegX1), arm64Reloc("_f", ARM64RelocMachOPageOff)}}, want: "add x1, x1, _f@PAGEOFF"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.inst.String())
		})
	}
}

func TestProgram_String(t *testing.T) {
	p := &Program[X64Inst]{Funcs: []*Func[X64Inst]{{
		Name:   "main",
		Global: true,
		Blocks: []*Block[X64Inst]{
			{Insts: []X64Inst{{Op: X64PUSH, Size: 8, Dst: x64Reg(target.RegBP)}}},
			{Label: ".Lmain.0", Insts: []X64Inst{{Op: X64RET}}},
		},
	}}}

	// an unlabeled block runs straight on from the function's symbol
	assert.Equal(t, "\t.text\n\t.globl main\nmain:\n\tpushq %rbp\n.Lmain.0:\n\tret\n", p.String())
}

// testTarget is the target unit tests generate code for, whatever buildcfg resolved
var testTarget = target.X64SysV

// byteRegister matches any one-byte x64 register
const byteRegister = `%(?:[a-d]l|sil|dil|spl|bpl|r(?:8|9|1[0-5])b)`

// quadRegister matches any eight-byte x64 register
const quadRegister = `%(?:r[a-d]x|rsi|rdi|rsp|rbp|r(?:8|9|1[0-5]))`

// instructions lists the program's instructions without their indentation, leaving out labels and directives.
func instructions(asm string) []string {
	var insts []string
	for _, line := range strings.Split(asm, "\n") {
		inst, ok := strings.CutPrefix(line, "\t")
		if ok && !strings.HasPrefix(inst, ".") {
			insts = append(insts, inst)
		}
	}
	return insts
}

// labels lists the labels the program defines, in layout order.
func labels(asm string) []string {
	var ls []string
	for _, line := range strings.Split(asm, "\n") {
		if l, ok := strings.CutSuffix(line, ":"); ok && !strings.HasPrefix(line, "\t") {
			ls = append(ls, l)
		}
	}
	return ls
}

// mnemonic is the operation an instruction performs.
func mnemonic(inst string) string {
	op, _, _ := strings.Cut(inst, " ")
	return op
}

// operands lists an instruction's operands in AT&T order, sources before the destination.
func operands(inst string) []string {
	_, ops, ok := strings.Cut(inst, " ")
	if !ok {
		return nil
	}
	return strings.Split(ops, ", ")
}

// withMnemonic lists every instruction performing op.
func withMnemonic(asm string, op string) []string {
	var found []string
	for _, inst := range instructions(asm) {
		if mnemonic(inst) == op {
			found = append(found, inst)
		}
	}
	return found
}

// requireOnly returns the sole instruction performing op.
func requireOnly(t *testing.T, asm string, op string) string {
	t.Helper()
	found := withMnemonic(asm, op)
	require.Len(t, found, 1, "expected exactly one %q instruction in\n%s", op, asm)
	return found[0]
}

// indexOfMatch is the position of the first instruction matching pattern, or -1.
func indexOfMatch(asm string, pattern string) int {
	return slices.IndexFunc(instructions(asm), regexp.MustCompile(pattern).MatchString)
}

// requireLocalAddrRegister is the register an arm64 program forms its one local's address in
func requireLocalAddrRegister(t *testing.T, asm string) string {
	t.Helper()
	i := indexOfMatch(asm, `^sub x\d+, x29, #\d+$`)
	require.NotEqual(t, -1, i, "no local address formed in\n%s", asm)
	return operands(instructions(asm)[i])[0]
}

func assertContainsMatch(t *testing.T, asm string, pattern string) {
	t.Helper()
	assert.NotEqual(t, -1, indexOfMatch(asm, pattern), "no instruction matches %s in\n%s", pattern, asm)
}

// assertContainsSeq checks that the instructions appear in order, though not necessarily back to back.
func assertContainsSeq(t *testing.T, asm string, seq ...string) {
	t.Helper()
	rest := seq
	for _, inst := range instructions(asm) {
		if len(rest) > 0 && inst == rest[0] {
			rest = rest[1:]
		}
	}
	assert.Empty(t, rest, "instructions end before the sequence %q finishes in\n%s", seq, asm)
}

func assertNoSelfMoves(t *testing.T, asm string) {
	t.Helper()
	for _, inst := range instructions(asm) {
		ops := operands(inst)
		if strings.HasPrefix(mnemonic(inst), "mov") && len(ops) == 2 && ops[0] == ops[1] {
			assert.Fail(t, "a mov onto its own location survived codegen", inst)
		}
	}
}

func requireGeneratesAssembly(t *testing.T, src string) string {
	t.Helper()
	return requireGeneratesAssemblyFor(t, buildcfg.OSLinux, src)
}

// requireGeneratesARM64 generates arm64 Linux assembly for src
func requireGeneratesARM64(t *testing.T, src string) string {
	t.Helper()
	return requireGeneratesARM64For(t, buildcfg.OSLinux, src)
}

// requireGeneratesARM64For generates arm64 assembly for src under os's calling convention and symbol syntax
func requireGeneratesARM64For(t *testing.T, os buildcfg.OS, src string) string {
	t.Helper()
	tgt, err := target.For(buildcfg.ArchARM64, os)
	require.NoError(t, err)
	asm, err := GenerateAssembly(requireBuildSSAFor(t, tgt, src), WithTarget(buildcfg.ArchARM64, os))
	require.NoError(t, err)
	return asm
}

// requireGeneratesAssemblyFor generates testTarget's assembly for src, naming symbols the way os expects
func requireGeneratesAssemblyFor(t *testing.T, os buildcfg.OS, src string) string {
	t.Helper()
	asm, err := GenerateAssembly(requireBuildSSAFor(t, testTarget, src), WithTarget(testTarget.Arch, os))
	require.NoError(t, err)
	return asm
}

// requireBuildSSAFor builds and allocates src for tgt
func requireBuildSSAFor(t *testing.T, tgt *target.Target, src string) []*ssa.Func {
	t.Helper()

	tokens, err := lexer.Tokenize(strings.NewReader(src))
	require.NoError(t, err)

	funcs, err := parser.ParseProgram(tokens)
	require.NoError(t, err)

	allFuncs, err := semantic.Analyze(funcs)
	require.NoError(t, err)

	ssaFuncs, err := ssa.BuildAndAllocate(allFuncs, ssa.WithTarget(tgt))
	require.NoError(t, err)

	return ssaFuncs
}

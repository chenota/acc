package codegen

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/chenota/acc/internal/ssa"
	"github.com/chenota/acc/internal/target"
)

// X64Op is an x86-64 operation, independent of its operand size.
type X64Op int

const (
	X64MOV     X64Op = iota
	X64MOVSX         // sign-extends Src into the wider Dst
	X64MOVZX         // zero-extends Src into the wider Dst
	X64MOVLQZX       // zero-extends a long into a quad with a long move, which move elimination must keep
	X64LEA
	X64ADD
	X64SUB
	X64IMUL
	X64IDIV
	X64DIV
	X64SignExtendA // sign-extends the A register into D ahead of a divide
	X64NEG
	X64NOT
	X64AND
	X64OR
	X64XOR
	X64SHL
	X64SAR // shifts right, filling with the sign bit
	X64SHR // shifts right, filling with zeros
	X64CMP
	X64TEST
	X64SETE
	X64SETNE
	X64SETL
	X64SETLE
	X64SETG
	X64SETGE
	X64SETB
	X64SETBE
	X64SETA
	X64SETAE
	X64JMP
	X64JE
	X64JNE
	X64JL
	X64JLE
	X64JG
	X64JGE
	X64JB
	X64JBE
	X64JA
	X64JAE
	X64CALL
	X64RET
	X64PUSH
	X64POP
	X64XCHG
	X64UD2
)

var x64Mnemonics = map[X64Op]string{
	X64MOV:     "mov",
	X64MOVLQZX: "movl",
	X64LEA:     "lea",
	X64ADD:     "add",
	X64SUB:     "sub",
	X64IMUL:    "imul",
	X64IDIV:    "idiv",
	X64DIV:     "div",
	X64NEG:     "neg",
	X64NOT:     "not",
	X64AND:     "and",
	X64OR:      "or",
	X64XOR:     "xor",
	X64SHL:     "shl",
	X64SAR:     "sar",
	X64SHR:     "shr",
	X64CMP:     "cmp",
	X64TEST:    "test",
	X64SETE:    "sete",
	X64SETNE:   "setne",
	X64SETL:    "setl",
	X64SETLE:   "setle",
	X64SETG:    "setg",
	X64SETGE:   "setge",
	X64SETB:    "setb",
	X64SETBE:   "setbe",
	X64SETA:    "seta",
	X64SETAE:   "setae",
	X64JMP:     "jmp",
	X64JE:      "je",
	X64JNE:     "jne",
	X64JL:      "jl",
	X64JLE:     "jle",
	X64JG:      "jg",
	X64JGE:     "jge",
	X64JB:      "jb",
	X64JBE:     "jbe",
	X64JA:      "ja",
	X64JAE:     "jae",
	X64CALL:    "call",
	X64RET:     "ret",
	X64PUSH:    "push",
	X64POP:     "pop",
	X64XCHG:    "xchg",
	X64UD2:     "ud2",
}

// x64Suffixed holds the operations whose AT&T mnemonic names their operand size
var x64Suffixed = map[X64Op]bool{
	X64MOV: true, X64LEA: true, X64ADD: true, X64SUB: true, X64IMUL: true, X64IDIV: true, X64DIV: true,
	X64NEG: true, X64NOT: true, X64AND: true, X64OR: true, X64XOR: true, X64SHL: true, X64SAR: true, X64SHR: true,
	X64CMP: true, X64TEST: true, X64PUSH: true, X64POP: true, X64XCHG: true,
}

// X64Inst is one x86-64 instruction, whose register operands are Size bytes wide unless they give a width of their own.
type X64Inst struct {
	Op   X64Op
	Size int
	Src  X64Operand
	Dst  X64Operand
}

type X64OperandKind int

const (
	X64None X64OperandKind = iota
	X64Reg
	X64Imm
	X64Mem      // Offset bytes from the address in Reg
	X64Sym      // a label or symbol, as a jump or call target
	X64RipRel   // a label's address, relative to the instruction pointer
	X64Indirect // a jump or call target held in Reg
)

type X64Operand struct {
	Kind   X64OperandKind
	Reg    target.Register
	Size   int // a register's width, when it differs from its instruction's
	Imm    int64
	Offset int
	Sym    string
}

// String renders the instruction in AT&T syntax.
func (i X64Inst) String() string {
	op := i.mnemonic()
	src, dst := i.Src.text(i.Size), i.Dst.text(i.Size)
	switch {
	case dst == "":
		return op
	case src == "":
		return op + " " + dst
	default:
		return op + " " + src + ", " + dst
	}
}

func (i X64Inst) mnemonic() string {
	if i.Op == X64SignExtendA {
		if i.Size == 8 {
			return "cqo"
		}
		return "cdq"
	}
	switch i.Op {
	case X64MOVSX:
		// AT&T names both widths of an extending move
		return "movs" + x64SizeSuffix(i.Src.Size) + x64SizeSuffix(i.Size)
	case X64MOVZX:
		return "movz" + x64SizeSuffix(i.Src.Size) + x64SizeSuffix(i.Size)
	}
	m := x64Mnemonics[i.Op]
	if x64Suffixed[i.Op] {
		m += x64SizeSuffix(i.Size)
	}
	return m
}

func x64SizeSuffix(size int) string {
	switch size {
	case 1:
		return "b"
	case 2:
		return "w"
	case 4:
		return "l"
	default:
		return "q"
	}
}

func (o X64Operand) text(size int) string {
	switch o.Kind {
	case X64Reg:
		if o.Size != 0 {
			size = o.Size
		}
		return x64RegName(o.Reg, size)
	case X64Imm:
		return "$" + strconv.FormatInt(o.Imm, 10)
	case X64Mem:
		return fmt.Sprintf("%d(%s)", o.Offset, x64RegName(o.Reg, 8))
	case X64Sym:
		return o.Sym
	case X64RipRel:
		return o.Sym + "(%rip)"
	case X64Indirect:
		// an address is always full width
		return "*" + x64RegName(o.Reg, 8)
	}
	return ""
}

var x64ClassicRegs = map[target.Register][4]string{
	target.RegA:  {"al", "ax", "eax", "rax"},
	target.RegB:  {"bl", "bx", "ebx", "rbx"},
	target.RegC:  {"cl", "cx", "ecx", "rcx"},
	target.RegD:  {"dl", "dx", "edx", "rdx"},
	target.RegSI: {"sil", "si", "esi", "rsi"},
	target.RegDI: {"dil", "di", "edi", "rdi"},
	target.RegSP: {"spl", "sp", "esp", "rsp"},
	target.RegBP: {"bpl", "bp", "ebp", "rbp"},
}

// x64RegName names reg at the given width; anything unnameable comes out as text no assembler accepts
func x64RegName(reg target.Register, size int) string {
	width := map[int]int{1: 0, 2: 1, 4: 2, 8: 3}
	w, ok := width[size]
	if !ok {
		return fmt.Sprintf("%%!badsize(%d,%d)", reg, size)
	}
	if names, ok := x64ClassicRegs[reg]; ok {
		return "%" + names[w]
	}
	if reg >= target.Reg8 && reg <= target.Reg15 {
		return fmt.Sprintf("%%r%d%s", reg, [4]string{"b", "w", "d", ""}[w])
	}
	return fmt.Sprintf("%%!badreg(%d)", reg)
}

// x64 generates x86-64 instructions.
type x64 struct{}

var _ arch[X64Inst] = x64{}

var (
	basePointer  = x64Reg(target.RegBP)
	stackPointer = x64Reg(target.RegSP)
)

// generateX64 lowers allocated SSA functions to x86-64 instructions.
func generateX64(program []*ssa.Func, s symbols) (*Program[X64Inst], error) {
	p, err := generate(x64{}, s, program)
	if err != nil {
		return nil, err
	}

	for _, f := range p.Funcs {
		for _, b := range f.Blocks {
			b.Insts = movElim(b.Insts)
		}
	}

	return p, nil
}

func (x64) prologue(e *emitter[X64Inst], f *ssa.Func) {
	e.emit(
		X64Inst{Op: X64PUSH, Size: 8, Dst: basePointer},
		X64Inst{Op: X64MOV, Size: 8, Src: stackPointer, Dst: basePointer},
	)

	for _, s := range f.SavedRegisters() {
		e.emit(X64Inst{Op: X64PUSH, Size: 8, Dst: x64Reg(s.Reg)})
	}

	if adjust := x64StackAdjust(f); adjust > 0 {
		e.emit(X64Inst{Op: X64SUB, Size: 8, Src: x64Imm(int64(adjust)), Dst: stackPointer})
	}
}

func (x64) epilogue(e *emitter[X64Inst], f *ssa.Func) {
	if adjust := x64StackAdjust(f); adjust > 0 {
		e.emit(X64Inst{Op: X64ADD, Size: 8, Src: x64Imm(int64(adjust)), Dst: stackPointer})
	}

	// restore in reverse order so each pop mirrors its push
	for _, s := range slices.Backward(f.SavedRegisters()) {
		e.emit(X64Inst{Op: X64POP, Size: 8, Dst: x64Reg(s.Reg)})
	}

	e.emit(
		X64Inst{Op: X64POP, Size: 8, Dst: basePointer},
		X64Inst{Op: X64RET},
	)
}

// x64StackAdjust is how far the stack pointer moves past the saved registers' pushes to make room for the frame
func x64StackAdjust(f *ssa.Func) int {
	return f.FrameSize() - 8*len(f.SavedRegisters())
}

func (x64) terminator(e *emitter[X64Inst], f *ssa.Func, b, next *ssa.Block) error {
	switch b.Kind {
	case ssa.BlockPlain:
		x64JumpUnlessNext(e, f, b.Successors[0], next)
	case ssa.BlockIf:
		// x64 can't branch on a register
		if !b.Control[0].Type.IsFlags() {
			return fmt.Errorf("no code generator for block %d branching on a bool", b.Id)
		}
		x64Branch(e, f, b, next, b.Cond)
	case ssa.BlockTerminate:
		// the block's trap already stopped the program
	case ssa.BlockRet:
		// the last block falls straight into the epilogue
		if next != nil {
			e.emit(X64Inst{Op: X64JMP, Dst: x64Sym(e.epilogueLabel(f))})
		}
	default:
		return fmt.Errorf("no code generator for kind %d of block %d", b.Kind, b.Id)
	}
	return nil
}

func x64Branch(e *emitter[X64Inst], f *ssa.Func, b, next *ssa.Block, cond ssa.Cond) {
	then, els := b.Then(), b.Else()
	if then == next {
		e.emit(X64Inst{Op: x64Jumps[cond.Inverse()], Dst: x64Sym(e.blockLabel(f, els))})
		return
	}

	e.emit(X64Inst{Op: x64Jumps[cond], Dst: x64Sym(e.blockLabel(f, then))})
	x64JumpUnlessNext(e, f, els, next)
}

func x64JumpUnlessNext(e *emitter[X64Inst], f *ssa.Func, target, next *ssa.Block) {
	if target != next {
		e.emit(X64Inst{Op: X64JMP, Dst: x64Sym(e.blockLabel(f, target))})
	}
}

func (x64) move(e *emitter[X64Inst], m move) {
	switch m.kind {
	case moveCopy:
		e.emit(X64Inst{Op: X64MOV, Size: m.size, Src: locOperand(m.src), Dst: locOperand(m.dst)})
	case moveSwap:
		// trading whole registers keeps each value intact whatever its size
		e.emit(X64Inst{Op: X64XCHG, Size: 8, Src: x64Reg(m.src.Reg), Dst: x64Reg(m.dst.Reg)})
	}
}

var x64SetOps = map[ssa.Cond]X64Op{
	ssa.CondEQ:  X64SETE,
	ssa.CondNE:  X64SETNE,
	ssa.CondLT:  X64SETL,
	ssa.CondLE:  X64SETLE,
	ssa.CondGT:  X64SETG,
	ssa.CondGE:  X64SETGE,
	ssa.CondULT: X64SETB,
	ssa.CondULE: X64SETBE,
	ssa.CondUGT: X64SETA,
	ssa.CondUGE: X64SETAE,
}

var x64Jumps = map[ssa.Cond]X64Op{
	ssa.CondEQ:  X64JE,
	ssa.CondNE:  X64JNE,
	ssa.CondLT:  X64JL,
	ssa.CondLE:  X64JLE,
	ssa.CondGT:  X64JG,
	ssa.CondGE:  X64JGE,
	ssa.CondULT: X64JB,
	ssa.CondULE: X64JBE,
	ssa.CondUGT: X64JA,
	ssa.CondUGE: X64JAE,
}

var x64Extensions = map[ssa.Op]X64Op{
	ssa.OpX64MOVSX: X64MOVSX,
	ssa.OpX64MOVZX: X64MOVZX,
}

var x64BinaryOps = map[ssa.Op]X64Op{
	ssa.OpX64ADD:  X64ADD,
	ssa.OpX64SUB:  X64SUB,
	ssa.OpX64IMUL: X64IMUL,
	ssa.OpX64AND:  X64AND,
	ssa.OpX64OR:   X64OR,
	ssa.OpX64XOR:  X64XOR,
}

var x64ShiftOps = map[ssa.Op]X64Op{
	ssa.OpX64SHL: X64SHL,
	ssa.OpX64SAR: X64SAR,
	ssa.OpX64SHR: X64SHR,
}

// x64ConstOps are the ops whose right operand is the constant lowering left in the value
var x64ConstOps = map[ssa.Op]X64Op{
	ssa.OpX64ANDconst: X64AND,
	ssa.OpX64XORconst: X64XOR,
	ssa.OpX64SHLconst: X64SHL,
	ssa.OpX64SARconst: X64SAR,
	ssa.OpX64SHRconst: X64SHR,
}

var x64UnaryOps = map[ssa.Op]X64Op{
	ssa.OpX64NEG: X64NEG,
	ssa.OpX64NOT: X64NOT,
}

func (x64) value(e *emitter[X64Inst], v *ssa.Value) error {
	size := v.Type.Size()

	switch v.Op {
	case ssa.OpX64MOVconst:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: x64Imm(v.Const()), Dst: toOperand(v)})
	case ssa.OpStaticLoad:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: slotOperand(v.Slot(), v.Offset()), Dst: toOperand(v)})
	case ssa.OpStaticStore:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Stored()), Dst: slotOperand(v.Slot(), v.Offset())})
	case ssa.OpX64LEAQslot:
		e.emit(X64Inst{Op: X64LEA, Size: 8, Src: slotOperand(v.Slot(), v.Offset()), Dst: toOperand(v)})
	case ssa.OpX64LEAQ:
		e.emit(X64Inst{Op: X64LEA, Size: 8, Src: indirect(v.Ptr(), v.Offset()), Dst: toOperand(v)})
	case ssa.OpX64MOVstore:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Stored()), Dst: indirect(v.Ptr(), v.Offset())})
	case ssa.OpX64MOVload:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: indirect(v.Ptr(), v.Offset()), Dst: toOperand(v)})
	case ssa.OpX64ADD, ssa.OpX64SUB, ssa.OpX64IMUL, ssa.OpX64AND, ssa.OpX64OR, ssa.OpX64XOR:
		if v.Op == ssa.OpX64IMUL {
			// imul has no two-operand byte form, and a wider product has the same low bytes
			size = max(size, 4)
		}
		e.emit(
			X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Args[0]), Dst: toOperand(v)},
			X64Inst{Op: x64BinaryOps[v.Op], Size: size, Src: toOperand(v.Args[1]), Dst: toOperand(v)},
		)
	case ssa.OpX64SHL, ssa.OpX64SAR, ssa.OpX64SHR:
		// the count is always read from cl
		count := toOperand(v.Args[1])
		count.Size = 1
		e.emit(
			X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Args[0]), Dst: toOperand(v)},
			X64Inst{Op: x64ShiftOps[v.Op], Size: size, Src: count, Dst: toOperand(v)},
		)
	case ssa.OpX64IDIV:
		// steal width from the things being divided, which can be wider than the quotient
		size = v.Args[1].Type.Size()
		// sign-extend the dividend into rdx before idiv divides rdx:rax, leaving the quotient in rax where v lives
		e.emit(
			X64Inst{Op: X64SignExtendA, Size: size},
			X64Inst{Op: X64IDIV, Size: size, Dst: toOperand(v.Args[1])},
		)
	case ssa.OpX64DIV:
		size = v.Args[1].Type.Size()
		// zero rdx before div divides rdx:rax, leaving the quotient in rax where v lives
		rdx := x64Reg(target.RegD)
		e.emit(
			X64Inst{Op: X64XOR, Size: 4, Src: rdx, Dst: rdx},
			X64Inst{Op: X64DIV, Size: size, Dst: toOperand(v.Args[1])},
		)
	case ssa.OpX64MOVSX, ssa.OpX64MOVZX:
		// the source keeps its own width, which the move names alongside the one it widens to
		src := toOperand(v.Args[0])
		src.Size = v.Args[0].Type.Size()
		e.emit(X64Inst{Op: x64Extensions[v.Op], Size: size, Src: src, Dst: toOperand(v)})
	case ssa.OpX64MOVLQZX:
		// a long move between the two registers' lower halves clears the destination's upper half
		e.emit(X64Inst{Op: X64MOVLQZX, Size: 4, Src: toOperand(v.Args[0]), Dst: toOperand(v)})
	case ssa.OpX64CMP:
		// steal width from the things being compared
		e.emit(X64Inst{Op: X64CMP, Size: v.Args[0].Type.Size(), Src: toOperand(v.Args[1]), Dst: toOperand(v.Args[0])})
	case ssa.OpX64SETcc:
		e.emit(X64Inst{Op: x64SetOps[v.Cond()], Size: size, Dst: toOperand(v)})
	case ssa.OpX64TEST:
		// steal width from the thing being tested
		e.emit(X64Inst{Op: X64TEST, Size: v.Args[0].Type.Size(), Src: toOperand(v.Args[0]), Dst: toOperand(v.Args[0])})
	case ssa.OpX64NEG, ssa.OpX64NOT:
		e.emit(
			X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Args[0]), Dst: toOperand(v)},
			X64Inst{Op: x64UnaryOps[v.Op], Size: size, Dst: toOperand(v)},
		)
	case ssa.OpX64ANDconst, ssa.OpX64XORconst, ssa.OpX64SHLconst, ssa.OpX64SARconst, ssa.OpX64SHRconst:
		e.emit(
			X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Args[0]), Dst: toOperand(v)},
			X64Inst{Op: x64ConstOps[v.Op], Size: size, Src: x64Imm(v.Const()), Dst: toOperand(v)},
		)
	case ssa.OpCopy:
		e.emit(X64Inst{Op: X64MOV, Size: size, Src: toOperand(v.Args[0]), Dst: toOperand(v)})
	case ssa.OpX64CALLstatic:
		e.emit(X64Inst{Op: X64CALL, Dst: x64Sym(e.funcLabel(v.Func()))})
	case ssa.OpX64CALLclosure:
		// jumps to the code pointer the closure carries alongside its environment
		e.emit(X64Inst{Op: X64CALL, Dst: X64Operand{Kind: X64Indirect, Reg: v.Code().Loc.Reg}})
	case ssa.OpX64UD2:
		e.emit(X64Inst{Op: X64UD2})
	case ssa.OpX64LEAQrip:
		// materializes a function's address as a value
		e.emit(X64Inst{Op: X64LEA, Size: 8, Src: X64Operand{Kind: X64RipRel, Sym: e.funcLabel(v.Func())}, Dst: toOperand(v)})
	case ssa.OpParam, ssa.OpResult, ssa.OpCallResult, ssa.OpClosurePtr, ssa.OpUnit, ssa.OpPhi:
		// placeholders values
	default:
		return fmt.Errorf("no code generator for op %s", v.Op)
	}
	return nil
}

// slotOperand is the memory operand addressing a slot in the current frame.
func slotOperand(s *ssa.Slot, offset int) X64Operand {
	return X64Operand{Kind: X64Mem, Reg: s.Loc.Reg, Offset: s.Loc.Offset + offset}
}

func indirect(ptr *ssa.Value, offset int) X64Operand {
	return X64Operand{Kind: X64Mem, Reg: ptr.Loc.Reg, Offset: offset}
}

func toOperand(v *ssa.Value) X64Operand {
	return locOperand(v.Loc)
}

// locOperand addresses the value held at loc
func locOperand(loc ssa.Location) X64Operand {
	switch loc.Kind {
	case ssa.LocRegister:
		return x64Reg(loc.Reg)
	case ssa.LocMemory:
		return X64Operand{Kind: X64Mem, Reg: loc.Reg, Offset: loc.Offset}
	}
	return X64Operand{}
}

func x64Reg(r target.Register) X64Operand {
	return X64Operand{Kind: X64Reg, Reg: r}
}

func x64Imm(v int64) X64Operand {
	return X64Operand{Kind: X64Imm, Imm: v}
}

func x64Sym(name string) X64Operand {
	return X64Operand{Kind: X64Sym, Sym: name}
}

// movElim eliminates redundant mov instructions
func movElim(insts []X64Inst) []X64Inst {
	return slices.DeleteFunc(insts, func(i X64Inst) bool {
		return i.Op == X64MOV && i.Src == i.Dst
	})
}

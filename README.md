# acc

The so back meter is off the charts. `acc` stands for [AlexC](https://github.com/chenota/alexc) Continued; it's a language that targets x64 assembly.

## Goals

The goal for this project is to create a feature-rich, compiled language that combines elements of languages like OCaml with the easy-to-read syntax and low-level control of systems languages like C. You can think of it like Go with pattern matching and a real option type.

## Building and Running

You can build `acc` with
```shell
make build
```

`acc` links every program against a small C runtime. If you edit [`internal/runtime/c/runtime.c`](internal/runtime/c/runtime.c), regenerate those objects with clang installed by running
```shell
make generate
```

You can view information on how to run `acc` with
```shell
acc --help
```

`acc` compiles for your machine unless you pass `--target`, which takes one of `x64-linux`, `x64-darwin`, `arm64-linux`, or `arm64-darwin`:
```shell
acc --target x64-linux -S main.acc
```

## Testing

`acc` contains two types of tests: unit tests and program tests.

The unit tests focus on individual components of the compiler and are most helpful as a development tool for me so I can be confident that individual components are functioning as expected. You can run them with
```shell
make test
```

The program tests are a little more interesting; they actually use `acc` to compile a binary from source code, run it, and validate the output against a set of golden files. These tests are super helpful for making sure new features I introduce into the language don't introduce regressions elsewhere, and act as the final gate on whether or not I can say a vertical slice is complete. You can run them with
```shell
make testp
```

The program tests compile for the machine running them unless you pick a target to test with `TARGET`:
```shell
make testp TARGET=x64-linux
```

## Vertical Slices

To help with maintainability, I'm planning to write this compiler in a series of vertical slices that each introduce a specific and well-tested feature. Once a feature is introduced, I cannot break it or else I'm FIRED! For each vertical slice I'll provide a goal and an updated grammar for the various parts of the language.

### Vertical Slice 1: Exit Code [Complete]

The first goal of this language is to have a main function that can return an exit code. This is really groundbreaking stuff!

#### Program Grammar (PEG)

```
Program   <- Function
Function  <- "fun" "main" "(" ")" "->" Type Block
Block     <- "{" Statement "}"
Statement <- "return" Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression = Integer ;
```

#### Type Grammar (EBNF)

```
Type = "int" ;
```

### Vertical Slice 2: Constant Arithmetic [Complete]

Return an exit code from the result of an arithmetic expression; this is deceptively simple since `acc` is going to implement constant folding but it's a necessary setup for the future.

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Atom { ( "*" | "/" ) Atom } ;
Atom       = Integer
           | "(" Expression ")" ;
```

### Vertical Slice 3: Variables [Complete]

`acc` at this point is still stuck with its only output being an exit code. I'd like to work towards being able to do file output via a format print, but to get to that point `acc` needs a couple of foundational constructs with variables being one of them. I've made the type in a declaration optional since the bidirectional type system naturally supports inference very well so it's not a huge lift to add support now.

#### Program Grammar (PEG)

```
Program     <- Function
Function    <- "fun" "main" "(" ")" "->" Type Block
Block       <- "{" Statement* "}"
Statement   <- Declaration / Assignment / Return
Declaration <- "let" Ident Type? "=" Expression ";"
Assignment  <- Ident "=" Expression ";"
Return      <- "return" Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Atom { ( "*" | "/" ) Atom } ;
Atom       = Integer
           | Ident
           | "(" Expression ")" ;
```

### Vertical Slice 4: Negation [Complete]

I want to get negative numbers out of the way now and they can help us introduce some foundational concepts like unary operations.

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = "-" Unary
           | Atom ;
Atom       = Integer
           | Ident
           | "(" Expression ")" ;
```

### Vertical Slice 5: Assignment Operators [Complete]

Another low-hanging fruit I'd like to knock out is assignment operators since everything is pretty much in place for them already. Can you tell I'm putting off functions since those'll be difficult?

#### Program Grammar (PEG)

```
Program      <- Function
Function     <- "fun" "main" "(" ")" "->" Type Block
Block        <- "{" Statement* "}"
Statement    <- Declaration / Assignment / AssignmentOp / Return
Declaration  <- "let" Ident Type? "=" Expression ";"
Assignment   <- Ident "=" Expression ";"
AssignmentOp <- Ident ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return       <- "return" Expression ";"
```

### Vertical Slice 6: Global Functions [Complete]

We can build on Vertical Slice 3 and add the last foundational construct we need before introducing a format print by adding functions.

#### Program Grammar (PEG)

```
Program      <- Function+
Function     <- "fun" Ident "(" Paramlist ")" "->" Type Block
Paramlist    <- ( Param ( "," Param )* )?
Param        <- Ident Type
Block        <- "{" Statement* "}"
Statement    <- Declaration / Assignment / AssignmentOp / Return
Declaration  <- "let" Ident Type? "=" Expression ";"
Assignment   <- Ident "=" Expression ";"
AssignmentOp <- Ident ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return       <- "return" Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = "-" Unary
           | Postfix ;
Postfix    = Atom { "(" [ Exprlist ] ")" } ;
Exprlist   = Expression { "," Expression } ;
Atom       = Integer
           | Ident
           | "(" Expression ")" ;
```

### Vertical Slice 7: Pointers [Complete]

We need referenced values to make closures work.

#### Program Grammar (PEG)

```
Program       <- Function+
Function      <- "fun" Ident "(" Paramlist ")" ( "->" Type )? Block
Paramlist     <- ( Param ( "," Param )* )?
Param         <- Ident Type
Block         <- "{" Statement* "}"
Statement     <- Declaration / Assignment / AssignmentOp / Return / CallStatement
Declaration   <- "let" Ident Type? "=" Expression ";"
Assignment    <- Expression "=" Expression ";"
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return        <- "return" Expression? ";"
CallStatement <- Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = ( "-" | "&" | "*" ) Unary
           | Postfix ;
Postfix    = Atom { "(" [ Exprlist ] ")" } ;
Exprlist   = Expression { "," Expression } ;
Atom       = Integer
           | Ident
           | "(" Expression ")" ;
```

#### Type Grammar (EBNF)

```
Type = "*" Type
     | "int" ;
```

### Vertical Slice 8: Tuples [Complete]

I was halfway through implementing closures when I realized I need some kind of fielded type for storing captured values. Yikes! Decided to go with tuples since they're all I need and the easiest to get off the ground.

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = ( "-" | "&" | "*" ) Unary
           | Postfix ;
Postfix    = Atom { Call | Field } ;
Call       = "(" [ Exprlist ] ")" ;
Field      = "." Integer ;
Exprlist   = Expression { "," Expression } [ "," ] ;
Atom       = Integer
           | Ident
           | "(" [ Exprlist ] ")" ;
```

#### Type Grammar (EBNF)

```
Type     = "*" Type
         | "(" [ Typelist ] ")"
         | "int" ;
Typelist = Type { "," Type } [ "," ] ;
```

### Vertical Slice 9: Nil [Complete]

I neglected to add the nil keyword in the earlier pointer effort, so I'm adding it in now since it's pretty low-hanging fruit and is necessary for recursive type work later.

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = ( "-" | "&" | "*" ) Unary
           | Postfix ;
Postfix    = Atom { Call | Field } ;
Call       = "(" [ Exprlist ] ")" ;
Field      = "." Integer ;
Exprlist   = Expression { "," Expression } [ "," ] ;
Atom       = Integer
           | Ident
           | "nil"
           | "(" [ Exprlist ] ")" ;
```

### Vertical Slice 10: Closures [Complete]

Closures let `acc` use functions as values.

#### Program Grammar (PEG)

```
Program       <- Function+
Function      <- "fun" Ident "(" Paramlist ")" ( "->" Type )? Block
Paramlist     <- ( Param ( "," Param )* )?
Param         <- Ident Type
Block         <- "{" Statement* "}"
Statement     <- Declaration / Assignment / AssignmentOp / Return / CallStatement
Declaration   <- "let" "rec"? Ident Type? "=" Expression ";"
Assignment    <- Expression "=" Expression ";"
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return        <- "return" Expression? ";"
CallStatement <- Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Unary { ( "*" | "/" ) Unary } ;
Unary      = ( "-" | "&" | "*" ) Unary
           | Postfix ;
Postfix    = Atom { Call | Field } ;
Call       = "(" [ Exprlist ] ")" ;
Field      = "." Integer ;
Exprlist   = Expression { "," Expression } [ "," ] ;
Atom       = Integer
           | Ident
           | "nil"
           | Lambda
           | "(" [ Exprlist ] ")" ;
Lambda     = "fun" "(" Paramlist ")" [ "->" Type ] Block ;
```

#### Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | "int" ;
Typelist = Type { "," Type } [ "," ] ;
```

### Vertical Slice 11: Control Flow [Complete]

I'd like to get into file I/O, but it's not reasonable to do so until we have control flow, so that's what I'm doing. Also this is going to be a HUGE shake up of the compiler's structure so it'll be good to get this out of the way early.

#### Program Grammar (PEG)

```
Program       <- Function+
Function      <- "fun" Ident "(" Paramlist ")" ( "->" Type )? Block
Paramlist     <- ( Param ( "," Param )* )?
Param         <- Ident Type
Block         <- "{" Statement* Expression? "}"
Statement     <- Declaration / Assignment / AssignmentOp / Return / Break / Continue / ExprStatement
Declaration   <- "let" "rec"? Ident Type? "=" Expression ";"
Assignment    <- Expression "=" Expression ";"
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return        <- "return" Expression? ";"
Break         <- "break" Expression? ";"
Continue      <- "continue" ";"
ExprStatement <- Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression  = Or ;
Or          = And { "||" And } ;
And         = Cmp { "&&" Cmp } ;
Cmp         = Add [ ( "==" | "!=" | "<" | "<=" | ">" | ">=" ) Add ] ;
Add         = Mul { ( "+" | "-" ) Mul } ;
Mul         = Unary { ( "*" | "/" ) Unary } ;
Unary       = ( "-" | "&" | "*" | "!" ) Unary
            | Postfix ;
Postfix     = Atom { Call | Field } ;
Call        = "(" [ Exprlist ] ")" ;
Field       = "." Integer ;
Exprlist    = Expression { "," Expression } [ "," ] ;
Atom        = Integer
            | Ident
            | "true" | "false"
            | "nil"
            | Lambda
            | Conditional
            | Loop
            | "(" [ Exprlist ] ")" ;
Lambda      = "fun" "(" Paramlist ")" [ "->" Type ] Block ;
Conditional = "if" Expression Block { "elif" Expression Block } [ "else" Block ] ;
Loop        = "loop" Block ;
```

#### Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | "int"
         | "bool" ;
Typelist = Type { "," Type } [ "," ] ;
```

### Vertical Slice 12: Introduce ARM64 [Complete]

This one is huge. I'd like to introduce ARM64 (Linux and MacOS) as a target for ACC.

#### Program Grammar (PEG)

```
Program       <- Function+
Function      <- "fun" Ident "(" Paramlist ")" ( "->" Type )? Block
Paramlist     <- ( Param ( "," Param )* )?
Param         <- Ident Type
Block         <- "{" Statement* Expression? "}"
Statement     <- Declaration / Assignment / AssignmentOp / Return / Break / Continue / ExprStatement
Declaration   <- "let" "rec"? Ident Type? "=" Expression ";"
Assignment    <- Expression "=" Expression ";"
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
Return        <- "return" Expression? ";"
Break         <- "break" Expression? ";"
Continue      <- "continue" ";"
ExprStatement <- Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression  = Or ;
Or          = And { "||" And } ;
And         = Cmp { "&&" Cmp } ;
Cmp         = Add [ ( "==" | "!=" | "<" | "<=" | ">" | ">=" ) Add ] ;
Add         = Mul { ( "+" | "-" ) Mul } ;
Mul         = Unary { ( "*" | "/" ) Unary } ;
Unary       = ( "-" | "&" | "*" | "!" ) Unary
            | Postfix ;
Postfix     = Atom { Call | Field } ;
Call        = "(" [ Exprlist ] ")" ;
Field       = "." Integer ;
Exprlist    = Expression { "," Expression } [ "," ] ;
Atom        = Integer
            | Ident
            | "true" | "false"
            | "nil"
            | Lambda
            | Conditional
            | Loop
            | "(" [ Exprlist ] ")" ;
Lambda      = "fun" "(" Paramlist ")" [ "->" Type ] Block ;
Conditional = "if" Expression Block { "elif" Expression Block } [ "else" Block ] ;
Loop        = "loop" Block ;
```

#### Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | "int"
         | "bool" ;
Typelist = Type { "," Type } [ "," ] ;
```

### Vertical Slice 13: More Integer Sizes [Complete]

To support file reading `acc` is going to need some more integer sizes.

#### Expression Grammar (EBNF)

```
Expression  = Or ;
Or          = And { "||" And } ;
And         = Cmp { "&&" Cmp } ;
Cmp         = Add [ ( "==" | "!=" | "<" | "<=" | ">" | ">=" ) Add ] ;
Add         = Mul { ( "+" | "-" ) Mul } ;
Mul         = Unary { ( "*" | "/" ) Unary } ;
Unary       = ( "-" | "&" | "*" | "!" ) Unary
            | Cast
            | Postfix ;
Cast        = "(" Type ")" Unary ;
Postfix     = Atom { Call | Field } ;
Call        = "(" [ Exprlist ] ")" ;
Field       = "." Integer ;
Exprlist    = Expression { "," Expression } [ "," ] ;
Atom        = Integer
            | Ident
            | "true" | "false"
            | "nil"
            | Lambda
            | Conditional
            | Loop
            | "(" [ Exprlist ] ")" ;
Lambda      = "fun" "(" Paramlist ")" [ "->" Type ] Block ;
Conditional = "if" Expression Block { "elif" Expression Block } [ "else" Block ] ;
Loop        = "loop" Block ;
```

#### Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | IntType
         | "bool" ;
IntType  = "int" | "int8" | "int16" | "int32" | "int64"
         | "uint8" | "uint16" | "uint32" | "uint64" ;
Typelist = Type { "," Type } [ "," ] ;
```

### Vertical Slice 14: Bitwise Operations [Work in Progress]

Add bitwise operations into `acc` to support a runtime rewrite.

#### Program Grammar (PEG)

```
Program       <- Function+
Function      <- "fun" Ident "(" Paramlist ")" ( "->" Type )? Block
Paramlist     <- ( Param ( "," Param )* )?
Param         <- Ident Type
Block         <- "{" Statement* Expression? "}"
Statement     <- Declaration / Assignment / AssignmentOp / Return / Break / Continue / ExprStatement
Declaration   <- "let" "rec"? Ident Type? "=" Expression ";"
Assignment    <- Expression "=" Expression ";"
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" / "&=" / "|=" / "^=" / "<<=" / ">>=" ) Expression ";"
Return        <- "return" Expression? ";"
Break         <- "break" Expression? ";"
Continue      <- "continue" ";"
ExprStatement <- Expression ";"
```

#### Expression Grammar (EBNF)

```
Expression  = Or ;
Or          = And { "||" And } ;
And         = Cmp { "&&" Cmp } ;
Cmp         = BitOr [ ( "==" | "!=" | "<" | "<=" | ">" | ">=" ) BitOr ] ;
BitOr       = BitXor { "|" BitXor } ;
BitXor      = BitAnd { "^" BitAnd } ;
BitAnd      = Shift { "&" Shift } ;
Shift       = Add { ( "<<" | ">>" ) Add } ;
Add         = Mul { ( "+" | "-" ) Mul } ;
Mul         = Unary { ( "*" | "/" ) Unary } ;
Unary       = ( "-" | "&" | "*" | "!" | "~" ) Unary
            | Cast
            | Postfix ;
Cast        = "(" Type ")" Unary ;
Postfix     = Atom { Call | Field } ;
Call        = "(" [ Exprlist ] ")" ;
Field       = "." Integer ;
Exprlist    = Expression { "," Expression } [ "," ] ;
Atom        = Integer
            | Ident
            | "true" | "false"
            | "nil"
            | Lambda
            | Conditional
            | Loop
            | "(" [ Exprlist ] ")" ;
Lambda      = "fun" "(" Paramlist ")" [ "->" Type ] Block ;
Conditional = "if" Expression Block { "elif" Expression Block } [ "else" Block ] ;
Loop        = "loop" Block ;
```

#### Notes

For shifts: 
- Signedness decides arithmetic vs logical (signed = arithmetic, unsigned = logical)
- Require that counts be unsigned integer types
- Counts that are too large are masked

### Vertical Slice 15: Arrays [Not Started]

Add arrays into `acc` to support a runtime rewrite.

### Vertical Slice 16: Improved Garbage Collector [Not Started]

The existing garbage collector is comically bad and limited to 1kb of memory allocated throughout a program's runtime, it needs improved.

### Vertical Slice 17: Strings and File Output [Not Started]

First real step towards file I/O is going to be writing to files in a super primitive way.

### Vertical Slice 18: File API and File Input [Not Started]

With a string base for working with files we can implement a useful file API.

### Vertical Slice 19: Floating Points [Not Started]

Add in floating points to improve `acc`'s math capabilities.

### Vertical Slice 20: Windows [Not Started]

Support Windows on both architectures. Gross and yucky.

### Vertical Slice 21: Runtime in acc [Not Started]

Rewrite the C in `acc`. While I'm not going to bootstrap the entire compiler quite yet, I think this is a good foray into that sort of thing.

### Vertical Slice 22: Assembler [Not Started]

Up until this point, `acc` has relied on gcc and clang to assemble and link its output. The first step towards getting rid of that dependency is having `acc` write its own object files, which the system linker can still link for now.

### Vertical Slice 23: Linker [Not Started]

With `acc` writing its own object files, the last step is linking them into executables `acc` no longer needs a C toolchain.

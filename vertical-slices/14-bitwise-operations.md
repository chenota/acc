# Vertical Slice 14: Bitwise Operations

Add bitwise operations into `acc` to support a runtime rewrite.

## Program Grammar (PEG)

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

## Expression Grammar (EBNF)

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

## Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | IntType
         | "bool" ;
IntType  = "int" | "int8" | "int16" | "int32" | "int64"
         | "uint" | "uint8" | "uint16" | "uint32" | "uint64" ;
Typelist = Type { "," Type } [ "," ] ;
```

## Integer Literals (EBNF)

```
Integer     = Decimal | Hex | Binary | Octal ;
Decimal     = Digits(0-9) ;
Hex         = "0x" Digits(0-9 a-f A-F) ;
Binary      = "0b" Digits(0-1) ;
Octal       = "0o" Digits(0-7) ;
Digits(d)   = d { [ "_" ] d } ;
```

## Notes

For shifts: 
- Untyped constant counts are checked against `uint`, which is a new unsigned mirror to `int` that I'm adding
- Signedness decides arithmetic vs logical (signed = arithmetic, unsigned = logical)
- Require that counts be unsigned integer types
- Counts that are too large are masked

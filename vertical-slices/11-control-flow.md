# Vertical Slice 11: Control Flow

I'd like to get into file I/O, but it's not reasonable to do so until `acc` has control flow, so that's what I'm doing. Also this is going to be a HUGE shake up of the compiler's structure so it'll be good to get this out of the way early.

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
AssignmentOp  <- Expression ( "+=" / "-=" / "*=" / "/=" ) Expression ";"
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

## Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | "int"
         | "bool" ;
Typelist = Type { "," Type } [ "," ] ;
```

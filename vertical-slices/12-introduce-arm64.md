# Vertical Slice 12: Introduce ARM64

This one is huge. I'd like to introduce ARM64 (Linux and MacOS) as a target for ACC.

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

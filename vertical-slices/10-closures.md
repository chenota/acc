# Vertical Slice 10: Closures

Closures let `acc` use functions as values.

## Program Grammar (PEG)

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

## Expression Grammar (EBNF)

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

## Type Grammar (EBNF)

```
Type     = "fun" "(" [ Typelist ] ")" [ "->" Type ]
         | "*" Type
         | "(" [ Typelist ] ")"
         | "int" ;
Typelist = Type { "," Type } [ "," ] ;
```

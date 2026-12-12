# Vertical Slice 7: Pointers

We need referenced values to make closures work.

## Program Grammar (PEG)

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

## Expression Grammar (EBNF)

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

## Type Grammar (EBNF)

```
Type = "*" Type
     | "int" ;
```

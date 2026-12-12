# Vertical Slice 6: Global Functions

We can build on Vertical Slice 3 and add the last foundational construct we need before introducing a format print by adding functions.

## Program Grammar (PEG)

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

## Expression Grammar (EBNF)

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

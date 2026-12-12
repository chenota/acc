# Vertical Slice 3: Variables

`acc` at this point is still stuck with its only output being an exit code. I'd like to work towards being able to do file output via a format print, but to get to that point `acc` needs a couple of foundational constructs with variables being one of them. I've made the type in a declaration optional since the bidirectional type system naturally supports inference very well so it's not a huge lift to add support now.

## Program Grammar (PEG)

```
Program     <- Function
Function    <- "fun" "main" "(" ")" "->" Type Block
Block       <- "{" Statement* "}"
Statement   <- Declaration / Assignment / Return
Declaration <- "let" Ident Type? "=" Expression ";"
Assignment  <- Ident "=" Expression ";"
Return      <- "return" Expression ";"
```

## Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Atom { ( "*" | "/" ) Atom } ;
Atom       = Integer
           | Ident
           | "(" Expression ")" ;
```

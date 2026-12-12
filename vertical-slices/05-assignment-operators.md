# Vertical Slice 5: Assignment Operators

Another low-hanging fruit I'd like to knock out is assignment operators since everything is pretty much in place for them already. Can you tell I'm putting off functions since those'll be difficult?

## Program Grammar (PEG)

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

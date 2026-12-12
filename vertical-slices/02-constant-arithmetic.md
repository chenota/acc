# Vertical Slice 2: Constant Arithmetic

Return an exit code from the result of an arithmetic expression; this is deceptively simple since `acc` is going to implement constant folding but it's a necessary setup for the future.

## Expression Grammar (EBNF)

```
Expression = Add ;
Add        = Mul { ( "+" | "-" ) Mul } ;
Mul        = Atom { ( "*" | "/" ) Atom } ;
Atom       = Integer
           | "(" Expression ")" ;
```

# Vertical Slice 4: Negation

I want to get negative numbers out of the way now and they can help us introduce some foundational concepts like unary operations.

## Expression Grammar (EBNF)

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

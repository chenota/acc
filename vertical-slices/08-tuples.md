# Vertical Slice 8: Tuples

I was halfway through implementing closures when I realized I need some kind of fielded type for storing captured values. Yikes! Decided to go with tuples since they're all I need and the easiest to get off the ground.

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
           | "(" [ Exprlist ] ")" ;
```

## Type Grammar (EBNF)

```
Type     = "*" Type
         | "(" [ Typelist ] ")"
         | "int" ;
Typelist = Type { "," Type } [ "," ] ;
```

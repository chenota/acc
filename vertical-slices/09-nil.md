# Vertical Slice 9: Nil

I neglected to add the nil keyword in the earlier pointer effort, so I'm adding it in now since it's pretty low-hanging fruit and is necessary for recursive type work later.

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
           | "(" [ Exprlist ] ")" ;
```

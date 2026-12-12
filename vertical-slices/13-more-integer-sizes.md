# Vertical Slice 13: More Integer Sizes

To support file reading `acc` is going to need some more integer sizes.

## Expression Grammar (EBNF)

```
Expression  = Or ;
Or          = And { "||" And } ;
And         = Cmp { "&&" Cmp } ;
Cmp         = Add [ ( "==" | "!=" | "<" | "<=" | ">" | ">=" ) Add ] ;
Add         = Mul { ( "+" | "-" ) Mul } ;
Mul         = Unary { ( "*" | "/" ) Unary } ;
Unary       = ( "-" | "&" | "*" | "!" ) Unary
            | Cast
            | Postfix ;
Cast        = "(" Type ")" Unary ;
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
         | IntType
         | "bool" ;
IntType  = "int" | "int8" | "int16" | "int32" | "int64"
         | "uint8" | "uint16" | "uint32" | "uint64" ;
Typelist = Type { "," Type } [ "," ] ;
```

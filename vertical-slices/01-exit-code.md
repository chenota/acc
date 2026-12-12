# Vertical Slice 1: Exit Code

The first goal of this language is to have a main function that can return an exit code. This is really groundbreaking stuff!

## Program Grammar (PEG)

```
Program   <- Function
Function  <- "fun" "main" "(" ")" "->" Type Block
Block     <- "{" Statement "}"
Statement <- "return" Expression ";"
```

## Expression Grammar (EBNF)

```
Expression = Integer ;
```

## Type Grammar (EBNF)

```
Type = "int" ;
```

# acc

The so back meter is off the charts. `acc` stands for [AlexC](https://github.com/chenota/alexc) Continued; it's a language that targets x64 assembly.

## Goals

The goal for this project is to create a feature-rich, compiled language that combines elements of languages like OCaml with the easy-to-read syntax and low-level control of systems languages like C. You can think of it like Go with pattern matching and a real option type.

## Building and Running

You can build `acc` with
```shell
make build
```

`acc` links every program against a small C runtime. If you edit [`internal/runtime/c/runtime.c`](internal/runtime/c/runtime.c), regenerate those objects with clang installed by running
```shell
make generate
```

You can view information on how to run `acc` with
```shell
acc --help
```

`acc` compiles for your machine unless you pass `--target`, which takes one of `x64-linux`, `x64-darwin`, `arm64-linux`, or `arm64-darwin`:
```shell
acc --target x64-linux -S main.acc
```

## Testing

`acc` contains two types of tests: unit tests and program tests.

The unit tests focus on individual components of the compiler and are most helpful as a development tool for me so I can be confident that individual components are functioning as expected. You can run them with
```shell
make test
```

The program tests are a little more interesting; they actually use `acc` to compile a binary from source code, run it, and validate the output against a set of golden files. These tests are super helpful for making sure new features I introduce into the language don't introduce regressions elsewhere, and act as the final gate on whether or not I can say a vertical slice is complete. You can run them with
```shell
make testp
```

The program tests compile for the machine running them unless you pick a target to test with `TARGET`:
```shell
make testp TARGET=x64-linux
```

## Vertical Slices

To help with maintainability, I'm planning to write this compiler in a series of vertical slices that each introduce a specific and well-tested feature. Once a feature is introduced, I cannot break it or else I'm FIRED! For each vertical slice I'll provide a goal and an updated grammar for the various parts of the language.

| # | Slice | Status |
|--:|-------|--------|
| 1 | [Exit Code](vertical-slices/01-exit-code.md) | Complete |
| 2 | [Constant Arithmetic](vertical-slices/02-constant-arithmetic.md) | Complete |
| 3 | [Variables](vertical-slices/03-variables.md) | Complete |
| 4 | [Negation](vertical-slices/04-negation.md) | Complete |
| 5 | [Assignment Operators](vertical-slices/05-assignment-operators.md) | Complete |
| 6 | [Global Functions](vertical-slices/06-global-functions.md) | Complete |
| 7 | [Pointers](vertical-slices/07-pointers.md) | Complete |
| 8 | [Tuples](vertical-slices/08-tuples.md) | Complete |
| 9 | [Nil](vertical-slices/09-nil.md) | Complete |
| 10 | [Closures](vertical-slices/10-closures.md) | Complete |
| 11 | [Control Flow](vertical-slices/11-control-flow.md) | Complete |
| 12 | [Introduce ARM64](vertical-slices/12-introduce-arm64.md) | Complete |
| 13 | [More Integer Sizes](vertical-slices/13-more-integer-sizes.md) | Complete |
| 14 | [Bitwise Operations](vertical-slices/14-bitwise-operations.md) | Work in Progress |
| 15 | [Arrays](vertical-slices/15-arrays.md) | Not Started |
| 16 | [Improved Garbage Collector](vertical-slices/16-improved-garbage-collector.md) | Not Started |
| 17 | [Strings and File Output](vertical-slices/17-strings-and-file-output.md) | Not Started |
| 18 | [File API and File Input](vertical-slices/18-file-api-and-file-input.md) | Not Started |
| 19 | [Floating Points](vertical-slices/19-floating-points.md) | Not Started |
| 20 | [Windows](vertical-slices/20-windows.md) | Not Started |
| 21 | [Runtime in acc](vertical-slices/21-runtime-in-acc.md) | Not Started |
| 22 | [Assembler](vertical-slices/22-assembler.md) | Not Started |
| 23 | [Linker](vertical-slices/23-linker.md) | Not Started |

# Vertical Slice 20: Assembler

Up until this point, `acc` has relied on gcc and clang to assemble and link its output. The first step towards getting rid of that dependency is having `acc` write its own object files, which the system linker can still link for now.

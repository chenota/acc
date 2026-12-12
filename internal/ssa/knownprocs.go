package ssa

import (
	"iter"
	"slices"
)

// knownprocs lowers known closure calls to static calls
func knownprocs(f *Func) error {
	for v := range knownClosureCalls(f) {
		code, env := v.Args[0], v.Args[1]
		callee := code.Func()
		args := slices.Clone(v.CallArgs())

		// we can hard-code the callee and remove the code pointer since it's statically known
		v.reset(OpStaticCall)
		v.setFunc(callee)

		if callee.hasEnv() {
			v.setArgs(append([]*Value{env}, args...)...)
		} else {
			// no environment; only include arguments
			v.setArgs(args...)
			f.removeIfDead(env)
		}
		f.removeIfDead(code)
	}
	return nil
}

func knownClosureCalls(f *Func) iter.Seq[*Value] {
	return func(yield func(*Value) bool) {
		for v := range f.OrderedValues() {
			// closure call on label addr
			if v.Op == OpClosureCall && v.Args[0].Op == OpLabelAddr {
				if !yield(v) {
					break
				}
			}
		}
	}
}

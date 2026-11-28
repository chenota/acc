package ssa

import (
	"iter"
	"slices"
)

// knownprocs lowers known closure calls to static calls
func knownprocs(f *Func) error {
	for v := range knownClosureCalls(f) {
		code, env := v.Args[0], v.Args[1]
		// TODO: This value system is the most confusing thing of all time I'd like to make it more clear what Ops store what at some point
		callee := code.Callee()
		args := slices.Clone(v.CallArgs())

		if callee.hasEnv() {
			v.setArgs(append([]*Value{env}, args...)...)
		} else {
			// no environment; only include arguments
			v.setArgs(args...)
			f.removeIfDead(env)
		}

		// we can hard-code the callee and remove the code pointer since it's statically known
		v.Value = callee
		v.Op = OpStaticCall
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

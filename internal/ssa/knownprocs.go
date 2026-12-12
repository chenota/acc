package ssa

import (
	"iter"
	"slices"
)

// knownprocs lowers known closure calls to static calls
func knownprocs(f *Func) error {
	for v := range knownClosureCalls(f) {
		code, env := v.Code(), v.Env()
		callee := code.Func()
		args := slices.Clone(v.CallArgs())

		// we can hard-code the callee and remove the code pointer since it's statically known
		v.reset(OpStaticCall)

		if callee.hasEnv() {
			v.setStaticCall(callee, env, args...)
		} else {
			v.setStaticCall(callee, nil, args...)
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
			if v.Op == OpClosureCall && v.Code().Op == OpLabelAddr {
				if !yield(v) {
					break
				}
			}
		}
	}
}

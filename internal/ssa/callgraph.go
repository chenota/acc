package ssa

import "slices"

// calleeFirst groups funcs into sets of mutually recursive functions, ordered so every group comes after the groups it calls into.
// Based on Tarjan, "Depth-First Search and Linear Graph Algorithms".
func calleeFirst(funcs []*Func) [][]*Func {
	t := &tarjan{
		inGraph: make(map[*Func]bool, len(funcs)),
		index:   make(map[*Func]int, len(funcs)),
		lowlink: make(map[*Func]int, len(funcs)),
		onStack: make(map[*Func]bool, len(funcs)),
	}
	for _, f := range funcs {
		t.inGraph[f] = true
	}

	for _, f := range funcs {
		if _, visited := t.index[f]; !visited {
			t.visit(f)
		}
	}

	return t.groups
}

// staticCallees lists each function f calls directly, in the order f first calls it
func staticCallees(f *Func) []*Func {
	var callees []*Func
	for v := range f.OrderedValues() {
		if v.Op == OpStaticCall && !slices.Contains(callees, v.Callee()) {
			callees = append(callees, v.Callee())
		}
	}
	return callees
}

type tarjan struct {
	inGraph map[*Func]bool
	index   map[*Func]int // order the walk first reached each function in
	lowlink map[*Func]int // lowest index reachable from each function while it's on the stack
	stack   []*Func       // functions reached whose group isn't known yet
	onStack map[*Func]bool
	next    int
	groups  [][]*Func
}

func (t *tarjan) visit(f *Func) {
	t.index[f] = t.next
	t.lowlink[f] = t.next
	t.next++
	t.stack = append(t.stack, f)
	t.onStack[f] = true

	for _, callee := range staticCallees(f) {
		// avoid tracking external functions
		if !t.inGraph[callee] {
			continue
		}
		if _, visited := t.index[callee]; !visited {
			t.visit(callee)
			t.lowlink[f] = min(t.lowlink[f], t.lowlink[callee])
		} else if t.onStack[callee] {
			t.lowlink[f] = min(t.lowlink[f], t.index[callee])
		}
	}

	// f is the first of its group the walk reached, so the group is everything above it on the stack
	if t.lowlink[f] != t.index[f] {
		return
	}
	i := slices.Index(t.stack, f)
	group := slices.Clone(t.stack[i:])
	t.stack = t.stack[:i]
	for _, g := range group {
		delete(t.onStack, g)
	}
	t.groups = append(t.groups, group)
}

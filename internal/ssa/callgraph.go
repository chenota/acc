package ssa

import (
	"math"
	"slices"
)

// calleeFirst groups funcs into sets of mutually recursive functions, ordered so every group comes after the groups it calls into.
// Based on Tarjan, "Depth-First Search and Linear Graph Algorithms".
func calleeFirst(funcs []*Func) [][]*Func {
	t := &tarjan{
		inGraph: make(map[*Func]bool, len(funcs)),
		index:   make(map[*Func]int, len(funcs)),
		lowlink: make(map[*Func]int, len(funcs)),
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
	index   map[*Func]int
	lowlink map[*Func]int
	stack   []*Func
	next    int
	groups  [][]*Func
}

func (t *tarjan) visit(f *Func) {
	// newly visited node: handle index and push to stack
	t.index[f], t.lowlink[f] = t.next, t.next
	t.next++
	t.stack = append(t.stack, f)

	// known callees are edges away from f to other funcs
	for _, callee := range staticCallees(f) {
		// avoid tracking external functions
		if !t.inGraph[callee] {
			continue
		}
		if _, visited := t.index[callee]; !visited {
			t.visit(callee)
		}
		t.lowlink[f] = min(t.lowlink[f], t.lowlink[callee])
	}

	// a node is the root of a group if its lowlink == index, only pop a group when we've exhausted one of those nodes
	if t.lowlink[f] != t.index[f] {
		return
	}
	i := slices.Index(t.stack, f)
	group := slices.Clone(t.stack[i:])
	t.stack = t.stack[:i]
	for _, g := range group {
		// once off the stack, update the func's lowlink so it's never taken again by the min operation
		t.lowlink[g] = math.MaxInt
	}
	t.groups = append(t.groups, group)
}

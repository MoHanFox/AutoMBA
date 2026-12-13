package mba

import "fmt"

// Mixed Boolean-Arithmetic identities, shift folding and bitwise-negation
// folding.
//
// Every rule below is an identity in the ring Z/(2^width), so it holds for
// signed and unsigned 32/64-bit arithmetic alike:
//
//	(a|b) + (a&b)    == a + b
//	(a|b) - (a&b)    == a ^ b
//	(a&b) + (a^b)    == a | b
//	(a|b) - (~a&b)   == a
//	(a^b) + 2*(a&b)  == a + b
//	(a^b) - 2*(~a&b) == a - b
//	(x<<n) + (x<<m)  == x * (2^n + 2^m)
//	~x + 1           == -x
//
// They are applied to additive chains only, after the operands have been
// normalised, so the rewriting stays local. The test suite checks each rule
// numerically and the sampled/Z3 verifiers re-check the whole output.

// addTerm is one term of an additive chain:
//
//	coeff * base, coeff * (base << shift), or coeff * ~base
type addTerm struct {
	coeff uint64
	base  *Expr
	shift uint
	tilde bool
}

// bitShape classifies a term base that is a two-operand bitwise expression.
// "andnot" means ~a & b, which is directed: swapping its operands changes the
// value.
type bitShape struct {
	op string // or, and, xor, andnot
	a  *Expr
	b  *Expr
}

func shapeOf(e *Expr) (bitShape, bool) {
	if e == nil || e.Kind != KBinary {
		return bitShape{}, false
	}
	switch e.Op {
	case "|":
		return bitShape{op: "or", a: e.Kids[0], b: e.Kids[1]}, true
	case "^":
		return bitShape{op: "xor", a: e.Kids[0], b: e.Kids[1]}, true
	case "&":
		l, r := e.Kids[0], e.Kids[1]
		if l.Kind == KUnary && l.Op == "~" {
			return bitShape{op: "andnot", a: l.Kids[0], b: r}, true
		}
		if r.Kind == KUnary && r.Op == "~" {
			return bitShape{op: "andnot", a: r.Kids[0], b: l}, true
		}
		return bitShape{op: "and", a: l, b: r}, true
	}
	return bitShape{}, false
}

// sameOperands reports whether two shapes are built from the same pair of
// operands. or/and/xor are commutative, andnot is not, so the pair may only be
// swapped when at most one side is andnot.
func sameOperands(x, y bitShape) bool {
	same := x.a.Key() == y.a.Key() && x.b.Key() == y.b.Key()
	swapped := x.a.Key() == y.b.Key() && x.b.Key() == y.a.Key()
	if x.op == "andnot" || y.op == "andnot" {
		return same || swapped
	}
	return same || swapped
}

// collectAdditive flattens an additive expression into signed terms plus a
// constant.
func (s *Simplifier) collectAdditive(e *Expr) ([]addTerm, uint64, bool) {
	m := maskFor(s.Width)
	var terms []addTerm
	constant := uint64(0)
	hasConstant := false
	var collect func(*Expr, uint64)
	collect = func(n *Expr, sign uint64) {
		switch {
		case n.Kind == KBinary && n.Op == "+":
			collect(n.Kids[0], sign)
			collect(n.Kids[1], sign)
		case n.Kind == KBinary && n.Op == "-":
			collect(n.Kids[0], sign)
			collect(n.Kids[1], (^sign+1)&m)
		case n.Kind == KUnary && n.Op == "-":
			collect(n.Kids[0], (^sign+1)&m)
		case n.Kind == KUnary && n.Op == "~":
			terms = append(terms, addTerm{coeff: sign, base: n.Kids[0], tilde: true})
		case n.Kind == KBinary && n.Op == "*":
			if n.Kids[0].Kind == KNum {
				collect(n.Kids[1], (sign*n.Kids[0].Num)&m)
			} else if n.Kids[1].Kind == KNum {
				collect(n.Kids[0], (sign*n.Kids[1].Num)&m)
			} else {
				terms = append(terms, addTerm{coeff: sign, base: n})
			}
		case n.Kind == KBinary && n.Op == "<<":
			if n.Kids[1].Kind == KNum && n.Kids[1].Num < uint64(s.Width) {
				terms = append(terms, addTerm{coeff: sign, base: n.Kids[0], shift: uint(n.Kids[1].Num)})
			} else {
				terms = append(terms, addTerm{coeff: sign, base: n})
			}
		case n.Kind == KNum:
			constant = (constant + sign*n.Num) & m
			hasConstant = true
		default:
			terms = append(terms, addTerm{coeff: sign, base: n})
		}
	}
	collect(e, 1)
	return terms, constant, hasConstant
}

// foldMixedTerms repeatedly applies the bitwise/arithmetic identities until no
// pair (or triple) matches.
func (s *Simplifier) foldMixedTerms(terms []addTerm) []addTerm {
	for pass := 0; pass < 8; pass++ {
		if idx, repl, ok := s.foldTriple(terms); ok {
			terms = spliceTerms(terms, idx, repl)
			continue
		}
		changed := false
		for i := 0; i < len(terms) && !changed; i++ {
			for j := i + 1; j < len(terms); j++ {
				repl, ok := s.foldMixedPair(terms[i], terms[j])
				if !ok {
					continue
				}
				terms = spliceTerms(terms, []int{i, j}, repl)
				changed = true
				break
			}
		}
		if !changed {
			break
		}
	}
	return terms
}

// spliceTerms removes the given indices and appends the replacements.
func spliceTerms(terms []addTerm, drop []int, repl []addTerm) []addTerm {
	removed := map[int]bool{}
	for _, i := range drop {
		removed[i] = true
	}
	out := make([]addTerm, 0, len(terms)+len(repl))
	for i, t := range terms {
		if !removed[i] {
			out = append(out, t)
		}
	}
	return append(out, repl...)
}

// findTerm returns the index of a plain term with the given base and
// coefficient, skipping the excluded indices.
func findTerm(terms []addTerm, key string, coeff uint64, skip map[int]bool) int {
	for i, t := range terms {
		if skip[i] || t.tilde || t.shift != 0 {
			continue
		}
		if t.coeff == coeff && t.base.Key() == key {
			return i
		}
	}
	return -1
}

// foldTriple matches the three-term form
//
//	a + b - 2*(a&b) == a ^ b   and   -a - b + 2*(a&b) == -(a ^ b)
func (s *Simplifier) foldTriple(terms []addTerm) ([]int, []addTerm, bool) {
	m := maskFor(s.Width)
	posTwo, negTwo := uint64(2), (m-1)&m
	for i, t := range terms {
		if t.tilde || t.shift != 0 {
			continue
		}
		if t.coeff != posTwo && t.coeff != negTwo {
			continue
		}
		sh, ok := shapeOf(t.base)
		if !ok || sh.op != "and" {
			continue
		}
		// -2*(a&b) needs +a and +b; +2*(a&b) needs -a and -b.
		want := uint64(1)
		sign := uint64(1)
		if t.coeff == posTwo {
			want = m
			sign = m
		}
		skip := map[int]bool{i: true}
		j := findTerm(terms, sh.a.Key(), want, skip)
		if j < 0 {
			continue
		}
		skip[j] = true
		k := findTerm(terms, sh.b.Key(), want, skip)
		if k < 0 {
			continue
		}
		return []int{i, j, k}, []addTerm{{coeff: sign, base: Binary("^", sh.a, sh.b)}}, true
	}
	return nil, nil, false
}

// foldMixedPair matches one identity against two terms.
func (s *Simplifier) foldMixedPair(x, y addTerm) ([]addTerm, bool) {
	if x.tilde || y.tilde || x.shift != 0 || y.shift != 0 {
		return nil, false
	}
	// x + (~x&y) == x | y. Only the complemented operand may appear as the
	// plain term: y + (~x&y) is not a | b.
	for _, dir := range [2][2]addTerm{{x, y}, {y, x}} {
		plain, other := dir[0], dir[1]
		if plain.coeff != 1 {
			continue
		}
		sh, ok := shapeOf(other.base)
		if !ok || sh.op != "andnot" || other.coeff != 1 {
			continue
		}
		if plain.base.Key() == sh.a.Key() {
			return []addTerm{{coeff: 1, base: Binary("|", sh.a, sh.b)}}, true
		}
	}
	sx, okx := shapeOf(x.base)
	sy, oky := shapeOf(y.base)
	if !okx || !oky || sx.op == sy.op || !sameOperands(sx, sy) {
		return nil, false
	}
	m := maskFor(s.Width)
	neg := func(c uint64) bool { return c == m }
	one := func(c uint64) bool { return c == 1 }
	two := func(c uint64) bool { return c == 2 }

	// Orient the pair so the first rule table row is (or, and) etc.
	first, second := sx, sy
	c1, c2 := x.coeff, y.coeff
	if first.op > second.op {
		first, second = second, first
		c1, c2 = c2, c1
	}
	// andnot carries the direction of the subtraction: (a|b) - (~a&b) == a.
	andn := sx
	if sy.op == "andnot" {
		andn = sy
	}

	switch first.op + "+" + second.op {
	case "and+or":
		// first is the & term, second is the | term.
		switch {
		case one(c1) && one(c2):
			// (a&b) + (a|b) == a + b
			return []addTerm{{coeff: 1, base: first.a}, {coeff: 1, base: first.b}}, true
		case one(c1) && neg(c2):
			// (a&b) - (a|b) == -(a ^ b)
			return []addTerm{{coeff: m, base: Binary("^", first.a, first.b)}}, true
		case neg(c1) && one(c2):
			// (a|b) - (a&b) == a ^ b
			return []addTerm{{coeff: 1, base: Binary("^", first.a, first.b)}}, true
		}
	case "and+xor":
		switch {
		case one(c1) && one(c2):
			return []addTerm{{coeff: 1, base: Binary("|", first.a, first.b)}}, true
		case neg(c1) && neg(c2):
			return []addTerm{{coeff: m, base: Binary("|", first.a, first.b)}}, true
		}
	case "andnot+or":
		// first is the ~a&b term, second is the | term.
		switch {
		case one(c1) && neg(c2):
			// (~a&b) - (a|b) == -a
			return []addTerm{{coeff: m, base: andn.a}}, true
		case neg(c1) && one(c2):
			// (a|b) - (~a&b) == a
			return []addTerm{{coeff: 1, base: andn.a}}, true
		}
	}
	// (a^b) + 2*(a&b) == a + b, (a^b) - 2*(~a&b) == a - b
	xterm, xshape := x, sx
	yterm, yshape := y, sy
	if yshape.op == "xor" {
		xterm, xshape, yterm, yshape = y, sy, x, sx
	}
	if xshape.op == "xor" && (yshape.op == "and" || yshape.op == "andnot") && sameOperands(xshape, yshape) {
		a, b := yshape.a, yshape.b
		switch {
		case yshape.op == "and" && one(xterm.coeff) && two(yterm.coeff):
			return []addTerm{{coeff: 1, base: a}, {coeff: 1, base: b}}, true
		case yshape.op == "and" && neg(xterm.coeff) && neg2(yterm.coeff, m):
			return []addTerm{{coeff: m, base: a}, {coeff: m, base: b}}, true
		case yshape.op == "andnot" && one(xterm.coeff) && neg2(yterm.coeff, m):
			return []addTerm{{coeff: 1, base: a}, {coeff: m, base: b}}, true
		case yshape.op == "andnot" && neg(xterm.coeff) && two(yterm.coeff):
			return []addTerm{{coeff: m, base: a}, {coeff: 1, base: b}}, true
		}
	}
	return nil, false
}

func neg2(c, m uint64) bool { return c == (m-1)&m }

// expandTildes rewrites sign*~base as -sign*base - sign, so ~x + 1 can collapse
// to -x.
func (s *Simplifier) expandTildes(terms []addTerm, constant uint64) ([]addTerm, uint64, bool) {
	m := maskFor(s.Width)
	out := make([]addTerm, 0, len(terms))
	found := false
	for _, t := range terms {
		if !t.tilde {
			out = append(out, t)
			continue
		}
		found = true
		out = append(out, addTerm{coeff: (0 - t.coeff) & m, base: t.base, shift: t.shift})
		constant = (constant - t.coeff) & m
	}
	return out, constant, found
}

// buildAdditive assembles terms back into an expression.
func (s *Simplifier) buildAdditive(terms []addTerm, constant uint64, hasConstant bool) *Expr {
	m := maskFor(s.Width)

	type groupKey struct {
		base  string
		shift uint
		tilde bool
	}
	agg := map[groupKey]uint64{}
	bases := map[string]*Expr{}
	var order []groupKey
	for _, t := range terms {
		k := groupKey{t.base.Key(), t.shift, t.tilde}
		if _, ok := agg[k]; !ok {
			order = append(order, k)
		}
		agg[k] = (agg[k] + t.coeff) & m
		bases[t.base.Key()] = t.base
	}

	var positive, negative []*Expr
	add := func(sign uint64, e *Expr) {
		if e == nil {
			return
		}
		if sign == m {
			negative = append(negative, e)
			return
		}
		positive = append(positive, e)
	}

	// Per base: fold shift terms into a coefficient. A lone "x << n" keeps its
	// spelling, but only when nothing else shares the base - otherwise the
	// other terms would be dropped.
	shiftTerms := map[string][]groupKey{}
	for _, k := range order {
		if k.shift != 0 && !k.tilde && agg[k] != 0 {
			shiftTerms[k.base] = append(shiftTerms[k.base], k)
		}
	}
	termCount := map[string]int{}
	for _, k := range order {
		if !k.tilde && agg[k] != 0 {
			termCount[k.base]++
		}
	}
	var plainOrder []string
	seenBase := map[string]bool{}
	for _, k := range order {
		if k.tilde {
			continue
		}
		if !seenBase[k.base] {
			seenBase[k.base] = true
			plainOrder = append(plainOrder, k.base)
		}
	}
	for _, bk := range plainOrder {
		total := uint64(0)
		for _, k := range order {
			if k.tilde || k.base != bk {
				continue
			}
			c := agg[k]
			if k.shift != 0 {
				c = (c << k.shift) & m
			}
			total = (total + c) & m
		}
		if total == 0 {
			continue
		}
		base := bases[bk]
		if termCount[bk] == 1 && len(shiftTerms[bk]) == 1 && agg[shiftTerms[bk][0]] == 1 {
			// x << n
			add(1, Binary("<<", base, Num(uint64(shiftTerms[bk][0].shift))))
			continue
		}
		if total&(1<<(s.Width-1)) != 0 && s.Width > 0 {
			abs := (^total + 1) & m
			add(m, s.multiplyConst(abs, base, 0))
		} else {
			add(1, s.multiplyConst(total, base, 0))
		}
	}
	// Bitwise negation terms keep their "~x" spelling unless expandTildes
	// already handled them.
	for _, k := range order {
		if !k.tilde {
			continue
		}
		c := agg[k]
		if c == 0 {
			continue
		}
		base := Unary("~", bases[k.base])
		if c&(1<<(s.Width-1)) != 0 && s.Width > 0 {
			abs := (^c + 1) & m
			add(m, s.multiplyConst(abs, base, 0))
		} else {
			add(1, s.multiplyConst(c, base, 0))
		}
	}

	var res *Expr
	for _, t := range positive {
		if res == nil {
			res = t
		} else {
			res = Binary("+", res, t)
		}
	}
	for _, t := range negative {
		if res == nil {
			res = Unary("-", t)
		} else {
			res = Binary("-", res, t)
		}
	}
	if hasConstant && constant != 0 {
		if s.Width > 0 && constant&(1<<(s.Width-1)) != 0 && constant != m {
			neg := (^constant + 1) & m
			if res == nil {
				res = Unary("-", Num(neg))
			} else {
				res = Binary("-", res, Num(neg))
			}
		} else if res == nil {
			res = Num(constant)
		} else {
			res = Binary("+", res, Num(constant))
		}
	}
	if res == nil {
		return Num(0)
	}
	return res
}

// combineAdditive is the "+"/"-" rewrite entry point: flatten, apply the mixed
// identities, then choose between the "~x" spelling and the "-x - 1" spelling
// by size.
func (s *Simplifier) combineAdditive(e *Expr) *Expr {
	terms, constant, hasConstant := s.collectAdditive(e)
	terms = s.foldMixedTerms(terms)
	if len(terms) == 0 {
		return Num(constant)
	}

	kept := s.buildAdditive(terms, constant, hasConstant)
	expanded, expandedConst, found := s.expandTildes(terms, constant)
	if !found {
		return kept
	}
	// expandTildes moves "-1" from every ~x into the constant, so the
	// constant can appear even when the source had no numeric literal.
	alt := s.buildAdditive(expanded, expandedConst, hasConstant || expandedConst != 0)
	if alt.Cost() < kept.Cost() {
		return alt
	}
	return kept
}

// normalizePredicates rewrites comparisons into the two primitive predicates
// plus an explicit negation, so that the bitwise pass can see complementary
// predicates as the same atom and cancel them:
//
//	a != b  ->  (a == b) ^ 1
//	a <= b  ->  (b < a)  ^ 1
//	a >= b  ->  (a < b)  ^ 1
//	a >  b  ->  b < a
//
// Everything here is only valid because a comparison yields exactly 0 or 1, so
// "x ^ 1" is its logical negation. The rewrite is applied inside bitwise
// expressions only; a standalone comparison keeps its original spelling.
func normalizePredicates(e *Expr) *Expr {
	if e == nil {
		return nil
	}
	out := e.Clone()
	for i, k := range e.Kids {
		out.Kids[i] = normalizePredicates(k)
	}
	if e.Kind != KBinary {
		return out
	}
	switch e.Op {
	case ">":
		return Binary("<", out.Kids[1], out.Kids[0])
	case ">=":
		return Binary("^", Binary("<", out.Kids[0], out.Kids[1]), Num(1))
	case "<=":
		return Binary("^", Binary("<", out.Kids[1], out.Kids[0]), Num(1))
	case "!=":
		return Binary("^", Binary("==", out.Kids[0], out.Kids[1]), Num(1))
	}
	return out
}

// isBoolValued reports whether an expression always evaluates to 0 or 1.
func isBoolValued(e *Expr) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case KUnary:
		return e.Op == "!"
	case KBinary:
		switch e.Op {
		case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
			return true
		}
	}
	return false
}

// predicateSimplify simplifies a bitwise expression whose atoms are all 0/1
// predicates. The generic ANF treats an atom as an arbitrary bit pattern, so it
// cannot see that p and p^1 are complementary; enumerating the {0,1} domain can.
func (s *Simplifier) predicateSimplify(e *Expr, depth int) *Expr {
	col := &anfCollector{s: s, seen: map[string]int{}}
	col.walk(e, depth+1)
	t := len(col.atoms)
	if t == 0 || t > s.MaxBitwiseAtoms || t > 3 {
		return nil
	}
	for _, a := range col.atoms {
		if !isBoolValued(a) {
			return nil
		}
	}
	abstraction := abstractAtoms(e, col.atoms)
	if abstraction == nil {
		return nil
	}
	n := 1 << t
	key := 0
	allZero, allOne := true, true
	for mask := 0; mask < n; mask++ {
		env := make(map[string]uint64, t)
		for i := range col.atoms {
			k := Var(fmt.Sprintf("__a%d", i)).Key()
			if mask&(1<<i) != 0 {
				env[k] = 1
			} else {
				env[k] = 0
			}
		}
		v, ok := Eval(abstraction, s.Width, env)
		if !ok {
			return nil
		}
		if v&^uint64(1) != 0 {
			// The expression leaves the 0/1 domain; this pass does not apply.
			return nil
		}
		if v == 1 {
			key |= 1 << mask
			allZero = false
		} else {
			allOne = false
		}
	}
	if allZero {
		return Num(0)
	}
	if allOne {
		return Num(1)
	}
	table := s.boolTable(t)
	if table == nil || key >= len(table) || table[key] == nil {
		return nil
	}
	return instantiateBool(table[key], col.atoms)
}

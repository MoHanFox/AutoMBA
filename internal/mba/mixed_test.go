package mba

import (
	"math/rand"
	"strings"
	"testing"
)

// TestMixedMBAIdentities pins the exact output of every rule in mixed.go.
func TestMixedMBAIdentities(t *testing.T) {
	cases := []struct{ in, want string }{
		// (a|b) + (a&b) == a + b
		{"(x | y) + (x & y)", "x + y"},
		{"(x & y) + (x | y)", "x + y"},
		// (a|b) - (a&b) == a ^ b
		{"(x | y) - (x & y)", "x ^ y"},
		// (a&b) - (a|b) == -(a ^ b)
		{"(x & y) - (x | y)", "-(x ^ y)"},
		// (a&b) + (a^b) == a | b
		{"(x & y) + (x ^ y)", "x | y"},
		// (a|b) - (~a&b) == a
		{"(x | y) - (~x & y)", "x"},
		{"(~x & y) - (x | y)", "-x"},
		// (a^b) + 2*(a&b) == a + b
		{"(x ^ y) + 2 * (x & y)", "x + y"},
		{"2 * (x & y) + (x ^ y)", "x + y"},
		// (a^b) - 2*(~a&b) == a - b
		{"(x ^ y) - 2 * (~x & y)", "x - y"},
		// a + b - 2*(a&b) == a ^ b
		{"(x + y) - 2 * (x & y)", "x ^ y"},
		{"2 * (x & y) - x - y", "-(x ^ y)"},
		// x + (~x&y) == x | y
		{"x + (~x & y)", "x | y"},
		{"y + (~y & x)", "y | x"},
		// shift folding
		{"(x << 3) + (x << 1)", "0xA * x"},
		{"(y << 2) - (y << 2)", "0"},
		{"(x << 4) + x", "0x11 * x"},
		// bitwise negation folding
		{"~x + 1", "-x"},
		{"~(x ^ y) + 1", "-(x ^ y)"},
		{"~x", "~x"},
		// predicate complements
		{"(x == y) | (x != y)", "1"},
		{"(x != y) ^ (x == y)", "1"},
		{"(x < y) ^ (y <= x)", "1"},
		{"(x <= y) & (x > y)", "0"},
		// combinations
		{"((x ^ y) - 2 * (~x & y)) + y", "x"},
		{"(a | b) + (a & b) + 7", "a + b + 7"},
	}
	for _, c := range cases {
		e, err := ParseExpression(c.in)
		if err != nil {
			t.Fatalf("parse %q: %v", c.in, err)
		}
		if got := New(32).Simplify(e).Format(32); got != c.want {
			t.Errorf("%s => %s, want %s", c.in, got, c.want)
		}
	}
}

// TestMixedMBAValues checks every identity numerically before the engine sees
// it: a rule that is wrong here would poison the simplifier.
func TestMixedMBAValues(t *testing.T) {
	rules := [][3]string{
		{"int", "(a | b) + (a & b)", "a + b"},
		{"int", "(a | b) - (a & b)", "a ^ b"},
		{"int", "(a & b) + (a ^ b)", "a | b"},
		{"int", "(a | b) - (~a & b)", "a"},
		{"int", "(a ^ b) + 2 * (a & b)", "a + b"},
		{"int", "(a ^ b) - 2 * (~a & b)", "a - b"},
		{"int", "(a + b) - 2 * (a & b)", "a ^ b"},
		{"int", "a + (~a & b)", "a | b"},
		{"int", "b + (~b & a)", "a | b"},
		{"int", "(a << 3) + (a << 1)", "a * 10"},
		{"int", "~a + 1", "-a"},
		{"int", "(a == b) | (a != b)", "1"},
		{"int", "(a < b) ^ (b <= a)", "1"},
	}
	env := map[string]uint64{}
	rng := rand.New(rand.NewSource(77))
	vals := []uint64{0, 1, 2, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFE, 0xFFFFFFFF}
	for i := 0; i < 64; i++ {
		vals = append(vals, rng.Uint64()&0xFFFFFFFF)
	}
	for _, rule := range rules {
		lhs, err := ParseExpression(rule[1])
		if err != nil {
			t.Fatalf("parse %q: %v", rule[1], err)
		}
		rhs, err := ParseExpression(rule[2])
		if err != nil {
			t.Fatalf("parse %q: %v", rule[2], err)
		}
		for _, a := range vals {
			for _, b := range vals[:12] {
				env[Var("a").Key()] = a
				env[Var("b").Key()] = b
				lv, ok1 := Eval(lhs, 32, env)
				rv, ok2 := Eval(rhs, 32, env)
				if !ok1 || !ok2 || lv != rv {
					t.Fatalf("%s (%#x,%#x): %#x != %#x", rule[1], a, b, lv, rv)
				}
			}
		}
	}
}

// randomMixed builds a random mixed Boolean-arithmetic expression.
func randomMixed(rng *rand.Rand, depth int) *Expr {
	if depth <= 0 || rng.Intn(5) == 0 {
		switch rng.Intn(5) {
		case 0, 1:
			return Var("x")
		case 2:
			return Var("y")
		case 3:
			return Num(rng.Uint64() & 0xFFFFFFFF)
		default:
			return Var("z")
		}
	}
	switch rng.Intn(9) {
	case 0:
		return Binary("|", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 1:
		return Binary("&", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 2:
		return Binary("^", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 3:
		return Binary("+", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 4:
		return Binary("-", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 5:
		return Binary("*", randomMixed(rng, depth-1), randomMixed(rng, depth-1))
	case 6:
		return Unary("~", randomMixed(rng, depth-1))
	case 7:
		return Binary("<<", randomMixed(rng, depth-1), Num(uint64(rng.Intn(6))))
	default:
		return Unary("-", randomMixed(rng, depth-1))
	}
}

// TestRandomMixedEquivalence is the soundness net for the mixed rewrites: the
// simplified expression must match the original on random inputs.
func TestRandomMixedEquivalence(t *testing.T) {
	rng := rand.New(rand.NewSource(20261213))
	s := New(32)
	for i := 0; i < 400; i++ {
		e := randomMixed(rng, 4)
		out := s.Simplify(e)
		formatted := out.Format(32)
		reparsed, err := ParseExpression(formatted)
		if err != nil {
			t.Fatalf("case %d: output does not parse: %s: %v", i, formatted, err)
		}
		for trial := 0; trial < 24; trial++ {
			env := map[string]uint64{
				Var("x").Key(): rng.Uint64() & 0xFFFFFFFF,
				Var("y").Key(): rng.Uint64() & 0xFFFFFFFF,
				Var("z").Key(): rng.Uint64() & 0xFFFFFFFF,
			}
			want, ok1 := Eval(e, 32, env)
			got, ok2 := Eval(reparsed, 32, env)
			if !ok1 || !ok2 || want != got {
				t.Fatalf("case %d: %s => %s: %#x != %#x", i, e.Format(32), formatted, want, got)
			}
		}
	}
}

// TestMixedUnderSignedSemantics runs the same identities through the signed
// entry points; every rule lives in Z/(2^n), so the values must match too.
func TestMixedUnderSignedSemantics(t *testing.T) {
	s := NewWithOptions(32, Options{Signed: true, ExtendedC: true})
	for i := 0; i < 200; i++ {
		rng := rand.New(rand.NewSource(int64(i)))
		e := randomMixed(rng, 3)
		out := s.Simplify(e)
		reparsed, err := ParseExpression(out.Format(32))
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		for trial := 0; trial < 12; trial++ {
			env := map[string]uint64{
				Var("x").Key(): rng.Uint64() & 0xFFFFFFFF,
				Var("y").Key(): rng.Uint64() & 0xFFFFFFFF,
				Var("z").Key(): rng.Uint64() & 0xFFFFFFFF,
			}
			want, ok1 := EvalSigned(e, 32, true, env)
			got, ok2 := EvalSigned(reparsed, 32, true, env)
			if !ok1 || !ok2 || want != got {
				t.Fatalf("signed case %d: %s => %s: %#x != %#x", i, e.Format(32), out.Format(32), want, got)
			}
		}
	}
}

// TestMixedStatementsEquivalent checks the rewrites on full statements, which
// is the shape the GUI and CLI actually receive.
func TestMixedStatementsEquivalent(t *testing.T) {
	codes := []string{
		"v4 = (x | y) + (x & y);\nv5 = (x | y) - (x & y);\nv6 = v4 ^ v5;\n*a1 += v4 + v5;",
		"v4 = (x ^ y) - 2 * (~x & y);\nv5 = (x - y) - v4;\nv6 = v4 + y;\n*a2 = v5;",
		"v4 = (x | y) - (~x & y);\nv5 = (x & y) + (x ^ y);\nv6 = v4 ^ v5;",
		"v4 = (x << 3) + (x << 1);\nv5 = (y << 2) - (y << 2);\nv6 = v4 ^ v5;\n*a1 += v4;",
		"v4 = (x == y) | (x != y);\nv5 = (x < y) ^ (y <= x);\nv6 = v4 & v5;",
		"v4 = ~x + 1;\nv5 = (x & y) + (x | y);\nv6 = ~(x ^ y) + 1;",
	}
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = true
	for _, code := range codes {
		out := ProcessWithOptions(code, 32, false, opt).Output
		if strings.TrimSpace(out) == "" {
			t.Fatalf("empty output for:\n%s", code)
		}
		v := VerifyCodeWithOptions(code, out, 32, opt)
		if v.Status != "passed" && v.Status != "unchanged" {
			t.Fatalf("verification %s: %s\ninput:\n%s\noutput:\n%s", v.Status, v.Message, code, out)
		}
	}
}

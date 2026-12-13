package mba

import (
	"fmt"
	"strings"
	"testing"
)

// runFragment executes a straight-line fragment with the given initial scalar
// values and returns the final environment. Memory writes are ignored; the
// tests only compare scalar results.
func runFragment(t *testing.T, code string, width uint, init map[string]uint64) map[string]uint64 {
	t.Helper()
	env := map[string]uint64{}
	for k, v := range init {
		env[Var(k).Key()] = v
	}
	for _, chunk := range splitStatements(code) {
		body := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(chunk), ";"))
		if body == "" {
			continue
		}
		at := findAssignment(body)
		if at == nil {
			continue
		}
		prefix := strings.TrimSpace(body[:at.start])
		if strings.HasPrefix(prefix, "*") {
			continue
		}
		name, ok := simpleLHSVar(prefix)
		if !ok {
			continue
		}
		e, err := ParseExpression(strings.TrimSpace(body[at.end:]))
		if err != nil {
			t.Fatalf("parse %q: %v", body, err)
		}
		rhs, ok := EvalSigned(e, width, true, env)
		if !ok {
			t.Fatalf("cannot evaluate %q", body)
		}
		old := env[Var(name).Key()]
		nv, ok := applyOp(at.op, old, rhs, width, true)
		if !ok {
			t.Fatalf("cannot apply %q", at.op)
		}
		env[Var(name).Key()] = nv
	}
	return env
}

func fragValue(env map[string]uint64, name string) uint64 {
	return env[Var(name).Key()]
}

// issue #1.1: CSE reused an expression whose inputs the first statement itself
// rewrote.
func TestCSEDoesNotCrossDependencyWrite(t *testing.T) {
	code := "a = (a + b) * (a + b);\ny = (a + b) * (a + b);"
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = true
	out := ProcessWithOptions(code, 32, false, opt).Output

	init := map[string]uint64{"a": 1, "b": 2}
	want := fragValue(runFragment(t, code, 32, init), "y")
	got := fragValue(runFragment(t, out, 32, init), "y")
	if want != 121 || got != want {
		t.Fatalf("y changed: want %#x, got %#x\noutput:\n%s", want, got, out)
	}
	if strings.Contains(out, "__cse") {
		t.Fatalf("unsafe CSE temporary was introduced:\n%s", out)
	}
}

// A dependency write in the middle of the range must still block CSE.
func TestCSEBlockedByMiddleDependencyWrite(t *testing.T) {
	code := "v1 = (a + b) * (a + b);\nb = 3;\n*a1 += (a + b) * (a + b);"
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = true
	out := ProcessWithOptions(code, 32, false, opt).Output
	if strings.Contains(out, "__cse") {
		t.Fatalf("unsafe CSE temporary was introduced:\n%s", out)
	}
}

// CSE must still fire on the stable case.
func TestCSEStillFiresWhenStable(t *testing.T) {
	code := "v1 = (a + b) * (a + b);\nv2 = (a + b) * (a + b);\n*a1 += v1 + v2;"
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = true
	out := ProcessWithOptions(code, 32, false, opt).Output
	if !strings.Contains(out, "__cse1") {
		t.Fatalf("expected CSE temporary:\n%s", out)
	}
}

// The CSE pass must remain equivalent on the bundled sample.
func TestCSESampleStaysEquivalent(t *testing.T) {
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = true
	out := ProcessWithOptions(sampleCode, 32, false, opt).Output
	v := VerifyCodeWithOptions(sampleCode, out, 32, opt)
	if v.Status != "passed" {
		t.Fatalf("CSE output did not verify: %s %s\n%s", v.Status, v.Message, out)
	}
}

// A temporary has to pay for its declaration: extracting a two-token
// subexpression used twice makes the fragment longer, not shorter.
func TestCSEDoesNotPayForItself(t *testing.T) {
	small := "v4 = (x | y) + (x & y);\nv5 = (x | y) - (x & y);"
	if out := EliminateCSE(small, 32, false); strings.Contains(out, "__cse") {
		t.Fatalf("unprofitable CSE was applied:\n%s", out)
	}

	big := "v4 = ((x ^ 0x12345678) & (y | 0x9ABCDEF0)) * ((x ^ 0x12345678) & (y | 0x9ABCDEF0));\n" +
		"v5 = ((x ^ 0x12345678) & (y | 0x9ABCDEF0)) + 1;"
	if out := EliminateCSE(big, 32, false); !strings.Contains(out, "__cse1") {
		t.Fatalf("profitable CSE was not applied:\n%s", out)
	}
}

// A candidate nested inside a bigger one can lose every occurrence to the outer
// temporary; declaring it would leave an unused variable behind.
func TestCSELeavesNoUnusedTemporary(t *testing.T) {
	code := "v4 = ((x ^ 0x12345678) & (y | 0x9ABCDEF0)) * ((x ^ 0x12345678) & (y | 0x9ABCDEF0));\n" +
		"v5 = ((x ^ 0x12345678) & (y | 0x9ABCDEF0)) * ((x ^ 0x12345678) & (y | 0x9ABCDEF0));\n" +
		"v6 = v4 ^ v5;"
	out := EliminateCSE(code, 32, false)
	used := false
	for i := 1; i <= 8; i++ {
		name := fmt.Sprintf("__cse%d", i)
		if !strings.Contains(out, name+" ") && !strings.Contains(out, name+" =") {
			continue
		}
		if strings.Count(out, name) < 2 {
			t.Fatalf("%s is declared but never used:\n%s", name, out)
		}
		used = true
	}
	if !used {
		t.Fatalf("expected at least one CSE temporary:\n%s", out)
	}
}

// issue #1.2.1: free scalars (read before any assignment) never varied, so a
// known-inequivalent pair was reported as 256 passing samples.
func TestSampledVerifierVariesFreeScalars(t *testing.T) {
	original := "a = (a + b) * (a + b);\ny = (a + b) * (a + b);"
	// The transform produced by the old CSE bug: y is computed from a stale a.
	broken := "int __cse1 = a + b;\na = __cse1 * __cse1;\ny = __cse1 * __cse1;"
	v := VerifyCode(original, broken, 32)
	if v.Status != "failed" {
		t.Fatalf("verifier must reject the known-bad transform, got %s: %s", v.Status, v.Message)
	}
}

// issue #1.2.2: a memory root used to switch off the comparison of scalar
// outputs.
func TestSampledVerifierComparesScalarsWithMemoryRoots(t *testing.T) {
	original := "a = 1;\nb = 2;\na = (a + b) * (a + b);\ny = (a + b) * (a + b);\n*p = 0;"
	broken := "int __cse1 = a + b;\na = __cse1 * __cse1;\ny = __cse1 * __cse1;\n*p = 0;"
	v := VerifyCode(original, broken, 32)
	if v.Status != "failed" {
		t.Fatalf("verifier must compare scalars next to memory, got %s: %s", v.Status, v.Message)
	}
}

// Names that the simplified fragment no longer defines must be reported instead
// of silently shrinking the comparison.
func TestSampledVerifierReportsUncheckedNames(t *testing.T) {
	v := VerifyCode("t = a + b;\ny = t * 2;", "y = (a + b) * 2;", 32)
	if v.Status != "passed" {
		t.Fatalf("unexpected status %s: %s", v.Status, v.Message)
	}
	if len(v.Unchecked) != 1 || v.Unchecked[0] != "t" {
		t.Fatalf("expected unchecked [t], got %v", v.Unchecked)
	}
}

// Identical fragments are not a successful sampling run.
func TestSampledVerifierReportsUnchanged(t *testing.T) {
	v := VerifyCode("y = a +  ;", "y = a +  ;", 32)
	if v.Status != "unchanged" {
		t.Fatalf("expected unchanged, got %s: %s", v.Status, v.Message)
	}
	if v.Cases != 0 {
		t.Fatalf("expected 0 cases, got %d", v.Cases)
	}
}

// A non-pure call cannot be modelled by deterministic sampling.
func TestSampledVerifierSkipsImpureCalls(t *testing.T) {
	opt := DefaultOptions()
	opt.ImpureCalls = []string{"foo"}
	v := VerifyCodeWithOptions("y = foo(x) ^ foo(x);", "y = 0;", 32, opt)
	if v.Status != "skipped" {
		t.Fatalf("expected skipped for impure calls, got %s: %s", v.Status, v.Message)
	}
}

// issue #1.3: the definition of t was dropped although y still read it.
func TestRefsKeepsDefinitionThatIsStillRead(t *testing.T) {
	code := "t = x + 1;\nx = 4;\ny = t;"
	opt := DefaultOptions()
	out := ProcessRefsWithOptions(code, 32, "x;y", false, opt).Output
	if !strings.Contains(out, "t = x + 1;") {
		t.Fatalf("definition of t was dropped:\n%s", out)
	}

	init := map[string]uint64{"x": 10}
	want := fragValue(runFragment(t, code, 32, init), "y")
	got := fragValue(runFragment(t, out, 32, init), "y")
	if want != 11 || got != want {
		t.Fatalf("y changed: want %#x, got %#x\noutput:\n%s", want, got, out)
	}
}

// A definition whose right-hand side reads the variable itself (a = (a+b)²)
// must still be folded into later uses: after inlining, the name reappears in
// the expanded expression, but it now refers to the original input, not to the
// eliminated definition.
func TestRefsInlinesSelfReferencingDefinition(t *testing.T) {
	code := "a = (a + b) * (a + b);\ny = (a + b) * (a + b);"
	out := ProcessRefsWithOptions(code, 32, "y", false, DefaultOptions()).Output
	want := "y = ((a + b) * (a + b) + b) * ((a + b) * (a + b) + b);"
	if strings.TrimSpace(out) != want {
		t.Fatalf("merge failed:\n got: %s\nwant: %s", out, want)
	}
	init := map[string]uint64{"a": 1, "b": 2}
	orig := fragValue(runFragment(t, code, 32, init), "y")
	merged := fragValue(runFragment(t, out, 32, init), "y")
	if orig != merged {
		t.Fatalf("semantics changed: original y=%#x, merged y=%#x", orig, merged)
	}
	v := VerifyCodeWithOptions(code, out, 32, DefaultOptions())
	if v.Status != "passed" {
		t.Fatalf("verification %s: %s", v.Status, v.Message)
	}
}

// A merged chain must keep every definition that is still read.
func TestRefsKeepsChainedDefinitions(t *testing.T) {
	code := "t = x + 1;\nu = t * 2;\nx = 4;\ny = u;"
	opt := DefaultOptions()
	out := ProcessRefsWithOptions(code, 32, "y", false, opt).Output
	init := map[string]uint64{"x": 10}
	want := fragValue(runFragment(t, code, 32, init), "y")
	got := fragValue(runFragment(t, out, 32, init), "y")
	if want != 22 || got != want {
		t.Fatalf("y changed: want %#x, got %#x\noutput:\n%s", want, got, out)
	}
}

// issue #1.4: the deep/merge fallbacks passed DefaultOptions() and lost Signed.
func TestFallbackPathsPreserveArithmeticOptions(t *testing.T) {
	code := "y = 0xFFFFFFFF >> 1;"
	opt := DefaultOptions()
	opt.Signed = true
	opt.CSE = false
	opt.DeadCode = false

	if got := ProcessWithOptions(code, 32, false, opt).Output; got != "y = -1;" {
		t.Fatalf("normal mode: %q", got)
	}
	if got := ProcessRefsWithOptions(code, 32, "", false, opt).Output; got != "y = -1;" {
		t.Fatalf("refs empty-roots fallback: %q", got)
	}
	if got := ProcessRefsWithOptions("if (x) {\n"+code+"\n}", 32, "y", false, opt).Output; !strings.Contains(got, "y = -1;") {
		t.Fatalf("refs control-flow fallback: %q", got)
	}
	if got := ProcessDeepWithOptions("if (x) {\n"+code+"\n}", 32, opt).Output; !strings.Contains(got, "y = -1;") {
		t.Fatalf("deep control-flow fallback: %q", got)
	}

	unsigned := DefaultOptions()
	unsigned.CSE = false
	unsigned.DeadCode = false
	if got := ProcessWithOptions(code, 32, false, unsigned).Output; got != "y = 0x7FFFFFFF;" {
		t.Fatalf("unsigned mode: %q", got)
	}
	if got := ProcessRefsWithOptions(code, 32, "", false, unsigned).Output; got != "y = 0x7FFFFFFF;" {
		t.Fatalf("unsigned refs fallback: %q", got)
	}
}

// issue #1.5: a function marked as non-pure was folded away together with both
// of its calls.
func TestImpureCallIsNeverFolded(t *testing.T) {
	opt := DefaultOptions()
	opt.CSE = false
	opt.DeadCode = false
	opt.ImpureCalls = []string{"foo"}

	code := "y = foo(x) ^ foo(x);"
	if got := ProcessRefsWithOptions(code, 32, "y", true, opt).Output; strings.Count(got, "foo(x)") != 2 {
		t.Fatalf("calls were folded away: %q", got)
	}
	if got := ProcessWithOptions(code, 32, false, opt).Output; strings.Count(got, "foo(x)") != 2 {
		t.Fatalf("normal mode folded the calls away: %q", got)
	}

	// A pure temporary may still be merged, but the call itself must run once.
	code2 := "t = foo(x);\ny = t + 1;\n*a1 = t + 2;"
	got := ProcessRefsWithOptions(code2, 32, "y;*a1", true, opt).Output
	if strings.Count(got, "foo(x)") != 1 {
		t.Fatalf("expected exactly one call:\n%s", got)
	}
}

// issue #1.6: statement lines and repeated assignments were reported wrongly.
func TestAnalyzeDefinitionsLinesAndRepeatedAssignments(t *testing.T) {
	code := "a = 1;\na = 2;\ny = a;"
	defs, steps := AnalyzeDefinitions(code, code, 32)
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(steps))
	}
	for i, s := range steps {
		if s.Line != i+1 {
			t.Errorf("step %d: line %d, want %d", i, s.Line, i+1)
		}
		if s.Before != s.After {
			t.Errorf("step %d: invented a transformation %q -> %q", i, s.Before, s.After)
		}
		if s.Reason != "kept" {
			t.Errorf("step %d: reason %q", i, s.Reason)
		}
	}
	if len(defs) != 2 {
		t.Fatalf("expected 2 definitions, got %d", len(defs))
	}
}

// A leading blank line must not shift statement lines.
func TestAnalyzeDefinitionsLeadingBlankLine(t *testing.T) {
	code := "\n\na = 1;\ny = a + a;"
	_, steps := AnalyzeDefinitions(code, code, 32)
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(steps))
	}
	if steps[0].Line != 3 || steps[1].Line != 4 {
		t.Fatalf("lines %d,%d, want 3,4", steps[0].Line, steps[1].Line)
	}
}

// issue #1.7.3: Dead Code must not delete explicitly kept roots.
func TestDeadCodeKeepsRoots(t *testing.T) {
	code := "y = x + 1;"
	opt := DefaultOptions()
	opt.DeadCode = true
	out := ProcessRefsWithOptions(code, 32, "y", false, opt).Output
	if strings.TrimSpace(out) != "y = x + 1;" {
		t.Fatalf("kept root was deleted: %q", out)
	}

	// Without a keep list the whole program must not vanish.
	res := ProcessWithOptions(code, 32, false, opt)
	if strings.TrimSpace(res.Output) == "" {
		t.Fatalf("all statements were deleted")
	}
	if len(res.Warnings) == 0 {
		t.Fatalf("expected a warning about the skipped pass")
	}
}

// issue #1.7.2: "simplified" must count real changes, not formatting.
func TestSimplifiedCountsOnlyRealChanges(t *testing.T) {
	if res := ProcessWithOptions("y = x + 1;", 32, false, DefaultOptions()); res.Simplified != 0 {
		t.Fatalf("formatting change counted as simplification: %d", res.Simplified)
	}
	if res := ProcessWithOptions("y = x + x;", 32, false, DefaultOptions()); res.Simplified != 1 {
		t.Fatalf("real simplification not counted: %d", res.Simplified)
	}
}

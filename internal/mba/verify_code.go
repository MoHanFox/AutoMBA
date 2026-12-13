package mba

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"strings"
)

// Verification is the result of a sampled differential check between the
// original and simplified code. Status is one of:
//
//	passed     - every sampled input produced the same observable output
//	failed     - a sampled input produced a different observable output
//	unchanged  - the two fragments are identical, so there is nothing to verify
//	skipped    - the fragments cannot be modelled or no output can be compared
type Verification struct {
	Status  string `json:"status"`
	Cases   int    `json:"cases"`
	Message string `json:"message,omitempty"`
	// Unchecked lists the observable names of the original that the simplified
	// fragment no longer defines, so they could not be compared.
	Unchecked []string `json:"unchecked,omitempty"`
}

type vStmt struct {
	root  string
	mem   bool
	op    string
	expr  *Expr
	isVar bool
}

type vProgram struct {
	stmts []vStmt
	roots []string
	vars  []string
}

func parseVProgram(code string, width uint) (vProgram, bool) {
	var p vProgram
	rootSet := map[string]bool{}
	varSet := map[string]bool{}
	for _, chunk := range splitStatements(code) {
		body := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(chunk), ";"))
		if body == "" {
			continue
		}
		at := findAssignment(body)
		if at == nil {
			// Braces / labels are harmless; anything else (a call statement,
			// return, control flow) cannot be modelled by this verifier.
			if body == "{" || body == "}" || strings.HasSuffix(body, "{") || strings.HasSuffix(body, "}") {
				continue
			}
			return p, false
		}
		prefix := strings.TrimSpace(body[:at.start])
		rhs := strings.TrimSpace(body[at.end:])
		e, err := ParseExpression(rhs)
		if err != nil {
			return p, false
		}
		stmt := vStmt{op: at.op, expr: e}
		if name, ok := simpleLHSVar(prefix); ok {
			stmt.root = name
			stmt.isVar = true
			if !varSet[name] {
				varSet[name] = true
				p.vars = append(p.vars, name)
			}
		} else if strings.HasPrefix(prefix, "*") {
			root := rootIdent(prefix)
			if root == "" {
				return p, false
			}
			stmt.root = root
			stmt.mem = true
			if !rootSet[root] {
				rootSet[root] = true
				p.roots = append(p.roots, root)
			}
		} else {
			return p, false
		}
		p.stmts = append(p.stmts, stmt)
	}
	return p, len(p.stmts) > 0
}

type vExec struct {
	width  uint
	signed bool
	mem    map[string]uint64
	vars   map[string]uint64
	trial  uint64
	opaque int
}

// newVExec builds an execution state for one sample. Every scalar that either
// program can read is initialised from (trial, name), so free scalars - those
// read before any assignment - still vary between samples. Both programs get
// the same seeds for the same trial, which is what makes the comparison a
// differential test instead of two unrelated runs.
func newVExec(width uint, signed bool, roots []string, vars []string, trial uint64) *vExec {
	x := &vExec{
		width:  width,
		signed: signed,
		mem:    map[string]uint64{},
		vars:   map[string]uint64{},
		trial:  trial,
	}
	for _, r := range roots {
		x.mem[r] = x.hashValue("init:" + r)
	}
	for _, v := range vars {
		x.vars[v] = x.hashValue("var:" + v)
	}
	return x
}

func (x *vExec) hashValue(key string) uint64 {
	h := fnv.New64a()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], x.trial)
	h.Write(b[:])
	h.Write([]byte(key))
	return h.Sum64() & maskFor(x.width)
}

func (x *vExec) opaqueValue(key string) uint64 {
	x.opaque++
	return x.hashValue(key)
}

// loadKey canonicalises common decompiler load shapes such as
// *(_DWORD *)&array[4 * v] so that a load is keyed by its array and evaluated
// index rather than by the spelling of the intermediate variable.
func (x *vExec) loadKey(e *Expr) string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case KCast:
		return x.loadKey(e.Kids[0])
	case KUnary:
		if e.Op == "&" {
			return x.addressKey(e.Kids[0])
		}
	case KIndex:
		return x.addressKey(e)
	}
	return ""
}

func (x *vExec) addressKey(e *Expr) string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case KIndex:
		idx, ok := x.eval(e.Kids[1])
		if !ok {
			return ""
		}
		return fmt.Sprintf("%s[%x]", e.Kids[0].Format(x.width), idx)
	case KVar:
		return e.Name
	case KMember:
		return e.Format(x.width)
	case KCast:
		return x.addressKey(e.Kids[0])
	}
	return ""
}

func (x *vExec) eval(e *Expr) (uint64, bool) {
	if e == nil {
		return 0, false
	}
	m := maskFor(x.width)
	switch e.Kind {
	case KNum:
		return e.Num & m, true
	case KVar:
		return x.vars[e.Name], true
	case KUnary:
		switch e.Op {
		case "*":
			if len(e.Kids) == 1 && e.Kids[0].Kind == KVar {
				if v, ok := x.mem[e.Kids[0].Name]; ok {
					x.opaque++
					return v, true
				}
			}
			if key := x.loadKey(e.Kids[0]); key != "" {
				return x.opaqueValue("load:" + key), true
			}
			return x.opaqueValue("load:" + e.Format(x.width)), true
		case "&":
			return x.opaqueValue("addr:" + e.Format(x.width)), true
		case "~", "-", "+", "!":
			v, ok := x.eval(e.Kids[0])
			if !ok {
				return 0, false
			}
			switch e.Op {
			case "~":
				return (^v) & m, true
			case "-":
				return (-v) & m, true
			case "+":
				return v, true
			default:
				if v == 0 {
					return 1, true
				}
				return 0, true
			}
		}
		return 0, false
	case KBinary:
		a, ok1 := x.eval(e.Kids[0])
		b, ok2 := x.eval(e.Kids[1])
		if !ok1 || !ok2 {
			return 0, false
		}
		sa, sb := toSigned(a, x.width), toSigned(b, x.width)
		switch e.Op {
		case "+":
			return (a + b) & m, true
		case "-":
			return (a - b) & m, true
		case "*":
			return (a * b) & m, true
		case "/":
			if b == 0 {
				return 0, false
			}
			if x.signed {
				return uint64(sa/sb) & m, true
			}
			return (a / b) & m, true
		case "%":
			if b == 0 {
				return 0, false
			}
			if x.signed {
				return uint64(sa%sb) & m, true
			}
			return (a % b) & m, true
		case "&":
			return a & b, true
		case "|":
			return a | b, true
		case "^":
			return a ^ b, true
		case "<<":
			if b >= uint64(x.width) {
				return 0, true
			}
			return (a << b) & m, true
		case ">>":
			if b >= uint64(x.width) {
				if x.signed && sa < 0 {
					return m, true
				}
				return 0, true
			}
			if x.signed {
				return uint64(sa>>b) & m, true
			}
			return (a >> b) & m, true
		case "==":
			return boolWord(a == b), true
		case "!=":
			return boolWord(a != b), true
		case "<":
			if x.signed {
				return boolWord(sa < sb), true
			}
			return boolWord(a < b), true
		case "<=":
			if x.signed {
				return boolWord(sa <= sb), true
			}
			return boolWord(a <= b), true
		case ">":
			if x.signed {
				return boolWord(sa > sb), true
			}
			return boolWord(a > b), true
		case ">=":
			if x.signed {
				return boolWord(sa >= sb), true
			}
			return boolWord(a >= b), true
		case "&&":
			return boolWord(a != 0 && b != 0), true
		case "||":
			return boolWord(a != 0 || b != 0), true
		}
		return 0, false
	case KTernary:
		c, ok := x.eval(e.Kids[0])
		if !ok {
			return 0, false
		}
		if c != 0 {
			return x.eval(e.Kids[1])
		}
		return x.eval(e.Kids[2])
	case KCast:
		return x.eval(e.Kids[0])
	case KCall:
		var vals []string
		for _, a := range e.Kids[1:] {
			v, ok := x.eval(a)
			if !ok {
				return 0, false
			}
			vals = append(vals, fmt.Sprintf("%x", v))
		}
		return x.opaqueValue("call:" + e.Kids[0].Format(x.width) + ":" + strings.Join(vals, ",")), true
	case KIndex:
		idx, ok := x.eval(e.Kids[1])
		if !ok {
			return 0, false
		}
		return x.opaqueValue(fmt.Sprintf("index:%s:%x", e.Kids[0].Format(x.width), idx)), true
	case KMember:
		return x.opaqueValue("member:" + e.Format(x.width)), true
	case KOpaque:
		return x.opaqueValue("opaque:" + e.Name), true
	}
	return 0, false
}

func applyOp(op string, old, rhs uint64, width uint, signed bool) (uint64, bool) {
	m := maskFor(width)
	so, sr := toSigned(old, width), toSigned(rhs, width)
	switch op {
	case "=":
		return rhs & m, true
	case "+=":
		return (old + rhs) & m, true
	case "-=":
		return (old - rhs) & m, true
	case "*=":
		return (old * rhs) & m, true
	case "/=":
		if rhs == 0 {
			return 0, false
		}
		if signed {
			return uint64(so/sr) & m, true
		}
		return (old / rhs) & m, true
	case "%=":
		if rhs == 0 {
			return 0, false
		}
		if signed {
			return uint64(so%sr) & m, true
		}
		return (old % rhs) & m, true
	case "&=":
		return old & rhs, true
	case "|=":
		return old | rhs, true
	case "^=":
		return old ^ rhs, true
	case "<<=":
		if rhs >= uint64(width) {
			return 0, true
		}
		return (old << rhs) & m, true
	case ">>=":
		if rhs >= uint64(width) {
			if signed && so < 0 {
				return m, true
			}
			return 0, true
		}
		if signed {
			return uint64(so>>rhs) & m, true
		}
		return (old >> rhs) & m, true
	}
	return 0, false
}

func (x *vExec) run(p vProgram) bool {
	for _, s := range p.stmts {
		v, ok := x.eval(s.expr)
		if !ok {
			return false
		}
		if s.isVar {
			old := x.vars[s.root]
			nv, ok := applyOp(s.op, old, v, x.width, x.signed)
			if !ok {
				return false
			}
			x.vars[s.root] = nv
		} else {
			old := x.mem[s.root]
			nv, ok := applyOp(s.op, old, v, x.width, x.signed)
			if !ok {
				return false
			}
			x.mem[s.root] = nv
		}
	}
	return true
}

// VerifyCode performs a deterministic sampled differential check. Calls and
// memory reads are modeled as deterministic opaque values so the two programs
// see the same external inputs. It is a strong sanity check, not a formal proof.
func VerifyCode(original, simplified string, width uint) Verification {
	return VerifyCodeWithOptions(original, simplified, width, DefaultOptions())
}

// readVars collects every scalar name that a program can read.
func readVars(p vProgram) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range p.stmts {
		var names []string
		s.expr.CollectVars(&names, map[string]bool{})
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func callNames(e *Expr, dst map[string]bool) {
	if e == nil {
		return
	}
	if e.Kind == KCall && len(e.Kids) > 0 && e.Kids[0].Kind == KVar {
		dst[e.Kids[0].Name] = true
	}
	for _, k := range e.Kids {
		callNames(k, dst)
	}
}

func programCallsImpure(p vProgram, impure map[string]bool) bool {
	calls := map[string]bool{}
	for _, s := range p.stmts {
		callNames(s.expr, calls)
	}
	for name := range calls {
		if impure[name] {
			return true
		}
	}
	return false
}

// checkOutputContract works out which names the simplified fragment still
// defines. Names that disappeared (locals merged away by Refs/Dead Code) cannot
// be compared and are reported as unchecked instead of being silently ignored.
func checkOutputContract(po, ps vProgram) (vars, roots, unchecked []string) {
	psVars := map[string]bool{}
	psRoots := map[string]bool{}
	for _, s := range ps.stmts {
		if s.isVar {
			psVars[s.root] = true
		} else {
			psRoots[s.root] = true
		}
	}
	for _, v := range po.vars {
		if psVars[v] {
			vars = append(vars, v)
		} else {
			unchecked = append(unchecked, v)
		}
	}
	for _, r := range po.roots {
		if psRoots[r] {
			roots = append(roots, r)
		} else {
			unchecked = append(unchecked, "*"+r)
		}
	}
	return vars, roots, unchecked
}

func VerifyCodeWithOptions(original, simplified string, width uint, opt Options) Verification {
	if width != 8 && width != 16 && width != 32 && width != 64 {
		width = 32
	}
	if strings.TrimSpace(original) == strings.TrimSpace(simplified) {
		return Verification{Status: "unchanged", Cases: 0, Message: "输出与输入相同，没有发生可验证的变换"}
	}
	po, ok := parseVProgram(original, width)
	if !ok {
		return Verification{Status: "skipped", Message: "验证仅支持直线赋值代码，输入无法建模"}
	}
	ps, ok := parseVProgram(simplified, width)
	if !ok {
		return Verification{Status: "skipped", Message: "验证仅支持直线赋值代码，结果无法建模"}
	}
	if impure := opt.impureSet(); len(impure) > 0 {
		if programCallsImpure(po, impure) || programCallsImpure(ps, impure) {
			return Verification{
				Status:  "skipped",
				Message: "抽样执行无法建模非纯函数的副作用与返回值变化，不能据此判定等价",
			}
		}
	}

	compareVars, compareRoots, unchecked := checkOutputContract(po, ps)
	if len(compareVars) == 0 && len(compareRoots) == 0 {
		return Verification{
			Status:    "skipped",
			Message:   "原始程序与化简结果没有共同的输出，无法确定输出契约",
			Unchecked: unchecked,
		}
	}

	// Both runs must see the same inputs, including free scalars that are read
	// before any assignment.
	seedsVars := map[string]bool{}
	var seedVars []string
	for _, v := range append(readVars(po), readVars(ps)...) {
		if !seedsVars[v] {
			seedsVars[v] = true
			seedVars = append(seedVars, v)
		}
	}
	seedsRoots := map[string]bool{}
	var seedRoots []string
	for _, r := range append(append([]string{}, po.roots...), ps.roots...) {
		if !seedsRoots[r] {
			seedsRoots[r] = true
			seedRoots = append(seedRoots, r)
		}
	}

	const trials = 256
	for trial := 0; trial < trials; trial++ {
		xo := newVExec(width, opt.Signed, seedRoots, seedVars, uint64(trial))
		xs := newVExec(width, opt.Signed, seedRoots, seedVars, uint64(trial))
		if !xo.run(po) || !xs.run(ps) {
			return Verification{Status: "skipped", Cases: trial, Message: "无法对其中一方求值", Unchecked: unchecked}
		}
		for _, root := range compareRoots {
			if xo.mem[root] != xs.mem[root] {
				return Verification{
					Status: "failed",
					Cases:  trial + 1,
					Message: fmt.Sprintf("采样 %d：*%s 不一致，原始 %#x，化简 %#x",
						trial+1, root, xo.mem[root], xs.mem[root]),
					Unchecked: unchecked,
				}
			}
		}
		for _, v := range compareVars {
			if xo.vars[v] != xs.vars[v] {
				return Verification{
					Status: "failed",
					Cases:  trial + 1,
					Message: fmt.Sprintf("采样 %d：%s 不一致，原始 %#x，化简 %#x",
						trial+1, v, xo.vars[v], xs.vars[v]),
					Unchecked: unchecked,
				}
			}
		}
	}
	msg := fmt.Sprintf("已通过 %d 组确定性抽样差分校验", trials)
	if len(unchecked) > 0 {
		msg += fmt.Sprintf("；化简结果不再定义的名称未参与比较：%s", strings.Join(unchecked, ", "))
	}
	return Verification{Status: "passed", Cases: trials, Message: msg, Unchecked: unchecked}
}

package mba

import (
	"fmt"
	"strings"
)

// ProcessRefs performs aggressive symbolic inlining while keeping only
// statements whose root reference is listed in keepRefs (for example
// "a1;a2;a3"). Pure scalar temporaries are eliminated; opaque calls and loads
// are inlined as atoms.
func ProcessRefs(code string, width uint, keepRefs string, preserveSideEffects bool) ProcessResult {
	return ProcessRefsWithOptions(code, width, keepRefs, preserveSideEffects, DefaultOptions())
}

func ProcessRefsWithOptions(code string, width uint, keepRefs string, preserveSideEffects bool, opt Options) ProcessResult {
	res := ProcessResult{}
	if width != 8 && width != 16 && width != 32 && width != 64 {
		width = 32
	}
	code = strings.TrimPrefix(code, "\ufeff")
	code = strings.ReplaceAll(code, "\r\n", "\n")
	code = strings.ReplaceAll(code, "\r", "\n")
	if strings.TrimSpace(code) == "" {
		res.Error = "请输入要简化的 C 表达式或代码"
		return res
	}
	if len(code) > maxInputBytes {
		res.Error = "输入过大（上限 512 KB）"
		return res
	}
	keep := parseKeepRefs(keepRefs)
	if len(keep) == 0 {
		out := ProcessWithOptions(code, width, false, opt)
		out.Warnings = append(out.Warnings, "未指定根变量，已退化为普通化简（保留原算术语义）")
		return out
	}
	if hasControlFlow(code) {
		out := ProcessWithOptions(code, width, false, opt)
		out.Warnings = append(out.Warnings, "检测到控制流，已退化为逐表达式化简（未做引用合并）")
		return out
	}

	rp := &refsProcessor{
		s:        NewWithOptions(width, opt),
		width:    width,
		keep:     keep,
		defs:     map[string]*defEntry{},
		pending:  map[string]*defEntry{},
		maxNodes: 40000,
		preserve: preserveSideEffects,
		impure:   opt.impureSet(),
	}
	for _, chunk := range splitStatements(code) {
		rp.processChunk(chunk)
	}

	out := rp.output()
	if opt.CSE {
		out = EliminateCSE(out, width, opt.Signed)
	}
	if opt.DeadCode {
		// The keep list is the output contract of this mode: never drop an
		// assignment to a requested root variable.
		trimmed := RemoveDeadCodeWithKeeps(out, width, keep)
		if strings.TrimSpace(trimmed) == "" && strings.TrimSpace(out) != "" {
			res.Warnings = append(res.Warnings, "Dead Code 会删除全部语句，已跳过该步骤")
		} else {
			out = trimmed
		}
	}
	res.Output = out
	res.Changed = res.Output != code
	res.Statements = rp.emitted
	res.Simplified = rp.eliminated
	res.Merged = rp.eliminated
	res.Passes = 1
	res.Warnings = dedupeWarnings(rp.warnings)
	if strings.TrimSpace(res.Output) == "" {
		res.Error = "没有与引用列表匹配的语句"
	}
	return res
}

type defEntry struct {
	name string
	expr *Expr
	pure bool
	used int
	line string
	// text is the statement that recreates this definition when a later
	// statement still reads the variable after the substitution was dropped.
	text string
	// missed counts reads that could not be expanded: the definition had been
	// invalidated, or the expansion limit was hit. Only then must the
	// defining statement stay in the output.
	missed int
}

type refOut struct {
	text string
	def  *defEntry
}

type refsProcessor struct {
	s          *Simplifier
	width      uint
	keep       map[string]bool
	defs       map[string]*defEntry
	pending    map[string]*defEntry
	out        []refOut
	warnings   []string
	maxNodes   int
	emitted    int
	eliminated int
	preserve   bool
	impure     map[string]bool
}

func parseKeepRefs(s string) map[string]bool {
	res := map[string]bool{}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	for _, f := range fields {
		f = strings.TrimSpace(f)
		f = strings.TrimLeft(f, "*&")
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		var b strings.Builder
		for i := 0; i < len(f); i++ {
			c := f[i]
			if isIdentPart(c) {
				b.WriteByte(c)
				continue
			}
			break
		}
		if b.Len() > 0 {
			res[b.String()] = true
		}
	}
	return res
}

// output emits the merged statements. A folded definition is re-emitted only
// when a later read could not be expanded (invalidated definition or expansion
// limit); a name that merely reappears inside an inlined expression is a
// reference to the original input variable, not to the eliminated one.
func (rp *refsProcessor) output() string {
	lines := make([]string, len(rp.out))
	for i := len(rp.out) - 1; i >= 0; i-- {
		o := rp.out[i]
		if o.text != "" {
			lines[i] = o.text
			continue
		}
		if o.def == nil {
			continue
		}
		if o.def.missed > 0 && o.def.text != "" {
			lines[i] = o.def.text
			continue
		}
		if o.def.used == 0 && !o.def.pure {
			// Preserve the side effect of a call/load whose value was never
			// consumed.
			lines[i] = o.def.line + o.def.expr.Format(rp.width) + ";"
		}
	}
	var out []string
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func (rp *refsProcessor) processChunk(chunk string) {
	trimmedLeft := strings.TrimLeft(chunk, " \t\r\n")
	leading := chunk[:len(chunk)-len(trimmedLeft)]
	if i := strings.LastIndexByte(leading, '\n'); i >= 0 {
		leading = leading[i+1:]
	}
	body := strings.TrimRight(trimmedLeft, " \t\r\n")
	if body == "" {
		return
	}
	hasSemi := false
	if strings.HasSuffix(body, ";") {
		hasSemi = true
		body = strings.TrimRight(body[:len(body)-1], " \t\r\n")
	}
	if body == "" {
		return
	}
	at := findAssignment(body)
	if at == nil {
		if rest, ok := stripReturn(body); ok {
			e, err := ParseExpression(strings.TrimSpace(rest))
			if err == nil {
				e = rp.subst(e)
				out := rp.s.Simplify(e).Format(rp.width)
				prefix := body[:len(body)-len(rest)]
				if prefix != "" && !strings.HasSuffix(prefix, " ") {
					prefix += " "
				}
				rp.emit(leading + prefix + out + semiIf(hasSemi))
				return
			}
		}
		if e, err := ParseExpression(strings.TrimSpace(body)); err == nil {
			e = rp.subst(e)
			out := rp.s.Simplify(e).Format(rp.width)
			rp.emit(leading + out + semiIf(hasSemi))
			return
		}
		// Keep labels, braces and anything else that is not an expression.
		rp.emit(leading + body + semiIf(hasSemi))
		return
	}

	prefix := strings.TrimRight(body[:at.start], " \t\r\n")
	rhs := strings.TrimSpace(body[at.end:])
	if prefix == "" || rhs == "" {
		rp.emit(leading + body + semiIf(hasSemi))
		return
	}
	e, err := ParseExpression(rhs)
	if err != nil {
		rp.emit(leading + body + semiIf(hasSemi))
		rp.warnings = append(rp.warnings, fmt.Sprintf("无法解析表达式 %q，已原样保留", truncate(rhs, 70)))
		return
	}

	name, isSimple := simpleLHSVar(prefix)
	root := rootIdent(prefix)
	kept := rp.keep[root]

	// A function listed as impure may have side effects, or may return a
	// different value on every call. Such a statement must stay verbatim:
	// simplifying it could delete both calls (x ^ x) or duplicate one call
	// while inlining.
	if hasImpureCall(e, rp.impure) {
		rp.emit(leading + prefix + " " + at.op + " " + e.Format(rp.width) + semiIf(hasSemi))
		if isSimple && root != "" {
			rp.invalidate(name)
			delete(rp.defs, name)
		}
		return
	}

	e = rp.subst(e)
	simplified := rp.s.Simplify(e)

	if isSimple && root != "" && !kept && at.op == "=" {
		pure := isPureExpr(simplified)
		if (rp.preserve && !pure) || hasImpureCall(simplified, rp.impure) {
			// Keep calls and memory reads at their original position so their
			// evaluation count/order is preserved.
			rp.invalidate(name)
			delete(rp.defs, name)
			rp.emit(leading + prefix + " = " + simplified.Format(rp.width) + semiIf(hasSemi))
			return
		}
		rp.invalidate(name)
		def := &defEntry{
			name: name, expr: simplified, pure: pure, line: leading,
			text: leading + prefix + " = " + simplified.Format(rp.width) + semiIf(hasSemi),
		}
		rp.defs[name] = def
		rp.pending[name] = def
		rp.out = append(rp.out, refOut{def: def})
		rp.eliminated++
		return
	}
	if isSimple && root != "" && !kept && at.op != "=" && strings.HasSuffix(at.op, "=") {
		// v += e  =>  v = v <op> e, then keep it as a definition.
		baseOp := strings.TrimSuffix(at.op, "=")
		combined := Binary(baseOp, Var(name), e)
		combined = rp.s.Simplify(rp.subst(combined))
		pure := isPureExpr(combined)
		if (rp.preserve && !pure) || hasImpureCall(combined, rp.impure) {
			rp.invalidate(name)
			delete(rp.defs, name)
			rp.emit(leading + prefix + " " + at.op + " " + simplified.Format(rp.width) + semiIf(hasSemi))
			return
		}
		rp.invalidate(name)
		def := &defEntry{
			name: name, expr: combined, pure: pure, line: leading,
			text: leading + prefix + " " + at.op + " " + simplified.Format(rp.width) + semiIf(hasSemi),
		}
		rp.defs[name] = def
		rp.pending[name] = def
		rp.out = append(rp.out, refOut{def: def})
		rp.eliminated++
		return
	}

	line := prefix + " " + at.op + " " + simplified.Format(rp.width) + semiIf(hasSemi)
	rp.emit(leading + line)
	if isSimple {
		rp.invalidate(name)
		if kept {
			delete(rp.defs, name)
		}
	}
}

func semiIf(has bool) string {
	if has {
		return ";"
	}
	return ""
}

func (rp *refsProcessor) emit(line string) {
	rp.out = append(rp.out, refOut{text: line})
	rp.emitted++
}

func (rp *refsProcessor) invalidate(name string) {
	for k, def := range rp.defs {
		if hasVar(def.expr, name) {
			delete(rp.defs, k)
		}
	}
}

func (rp *refsProcessor) subst(e *Expr) *Expr {
	if e == nil {
		return e
	}
	if len(rp.defs) == 0 && len(rp.pending) == 0 {
		return e
	}
	count := 0
	stack := map[string]bool{}
	var rec func(*Expr, int) *Expr
	rec = func(n *Expr, depth int) *Expr {
		if n == nil || depth > 100 {
			return n
		}
		if n.Kind == KVar {
			def, ok := rp.defs[n.Name]
			if ok && !stack[n.Name] {
				def.used++
				count += def.expr.Cost()
				if count > rp.maxNodes {
					rp.warnings = append(rp.warnings, "表达式展开过大，已停止继续内联部分变量")
					def.missed++
					return n.Clone()
				}
				stack[n.Name] = true
				r := rec(def.expr.Clone(), depth+1)
				delete(stack, n.Name)
				return r
			}
			if !ok {
				// The definition was invalidated earlier, so this read cannot
				// be expanded and its statement has to stay in the output.
				if pending, seen := rp.pending[n.Name]; seen {
					pending.missed++
				}
			}
			return n.Clone()
		}
		out := n.Clone()
		for i, k := range n.Kids {
			out.Kids[i] = rec(k, depth+1)
		}
		return out
	}
	return rec(e, 0)
}

// rootIdent extracts the base identifier of an lvalue: *a1 -> a1,
// a1->field -> a1, arr[i] -> arr, "unsigned int v5" -> v5.
func rootIdent(prefix string) string {
	toks, err := lexC(prefix)
	if err != nil {
		return ""
	}
	for _, t := range toks {
		if t.kind != tokIdent || typeWords[t.text] {
			continue
		}
		return t.text
	}
	return ""
}

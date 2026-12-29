package contract

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Limits that keep generated proofs small enough to finish.
const (
	maxWidth  = 1024
	maxWithin = 1024
)

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Functions a contract expression may call. old(x) is the value of x one
// cycle earlier, like Rattle's x.old; the rest are standard SystemVerilog.
var allowedFuncs = map[string]string{
	"old":        "$past",
	"$stable":    "$stable",
	"$rose":      "$rose",
	"$fell":      "$fell",
	"$countones": "$countones",
	"$onehot":    "$onehot",
	"$onehot0":   "$onehot0",
	"$signed":    "$signed",
	"$unsigned":  "$unsigned",
}

// Operators allowed inside an expression. Anything else (assignment,
// statement ends, event controls) is rejected so that a contract can only
// ever lower to an expression.
var exprOps = map[string]bool{
	"<<<": true, ">>>": true, "===": true, "!==": true, "==": true, "!=": true, "<=": true, ">=": true,
	"&&": true, "||": true, "<<": true, ">>": true, "~&": true, "~|": true, "~^": true, "^~": true,
	"!": true, "~": true, "&": true, "|": true, "^": true, "+": true, "-": true, "*": true, "/": true, "%": true,
	"<": true, ">": true, "?": true, ":": true, "(": true, ")": true, "[": true, "]": true, "{": true, "}": true, ",": true,
}

// Words a name in a contract may not use, because the lowered code uses them.
var reserved = map[string]bool{
	"module": true, "endmodule": true, "input": true, "output": true, "inout": true, "wire": true, "reg": true,
	"logic": true, "assign": true, "always": true, "initial": true, "begin": true, "end": true, "if": true,
	"else": true, "assert": true, "assume": true, "cover": true, "restrict": true, "property": true,
	"posedge": true, "negedge": true, "reset": true, "old": true, "equiv": true, "within": true, "on": true,
	"next": true, "ghost": true, "requires": true, "ensures": true, "invariant": true, "contract": true,
	"clock": true, "none": true, "protocol": true, "use": true, "rule": true, "reference": true, "in": true, "for": true, "case": true, "function": true,
	"task": true, "parameter": true, "localparam": true, "generate": true, "signed": true, "unsigned": true,
}

type parser struct {
	src     string
	toks    []token
	i       int
	c       *Contract
	pending []pendingExpr
}

// pendingExpr holds expression tokens until every name is known.
type pendingExpr struct {
	ghost       int // index into Ghosts, or -1 for a clause
	clause      int
	reset, next []token
	body        []token
	line        int
}

// Error is a contract error with its place.
type Error struct {
	File string
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.File == "" {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
}

func (p *parser) errf(line int, format string, args ...any) error {
	return &Error{File: p.c.File, Line: line, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) expectOp(op string) (token, error) {
	t := p.next()
	if t.kind != tOp || t.text != op {
		return t, p.errf(t.line, "expected %q, found %s", op, t)
	}
	return t, nil
}

func (p *parser) expectWord(w string) error {
	t := p.next()
	if t.kind != tIdent || t.text != w {
		return p.errf(t.line, "expected %q, found %s", w, t)
	}
	return nil
}

func (p *parser) name(what string) (token, error) {
	t := p.next()
	if t.kind != tIdent || !identRe.MatchString(t.text) {
		return t, p.errf(t.line, "expected a %s name, found %s", what, t)
	}
	if reserved[t.text] || strings.HasPrefix(t.text, "svc_") {
		return t, p.errf(t.line, "%q cannot be used as a %s name", t.text, what)
	}
	return t, nil
}

// Parse reads one contract block: `contract <module> { ... }`. src holds only
// the block; firstLine is the line it starts on in file. Names are checked by
// Bind, once the module's ports are known.
func Parse(file, src string, firstLine int) (*Contract, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, &Error{File: file, Line: firstLine, Msg: err.Error()}
	}
	for i := range toks {
		toks[i].line += firstLine - 1
	}
	p := &parser{src: src, toks: toks, c: &Contract{File: file}}
	p.c.parser = p
	if err := p.contract(); err != nil {
		return nil, err
	}
	return p.c, nil
}

func (p *parser) contract() error {
	if err := p.expectWord("contract"); err != nil {
		return err
	}
	name, err := p.name("module")
	if err != nil {
		return err
	}
	p.c.Module, p.c.Line = name.text, name.line
	if _, err := p.expectOp("{"); err != nil {
		return err
	}
	seenClock, seenReset := false, false
	for {
		t := p.peek()
		if t.kind == tOp && t.text == "}" {
			p.next()
			break
		}
		if t.kind != tIdent {
			return p.errf(t.line, "expected a declaration or clause, found %s", t)
		}
		switch t.text {
		case "clock":
			if seenClock {
				return p.errf(t.line, "clock is declared twice")
			}
			seenClock = true
			p.next()
			if err := p.clock(); err != nil {
				return err
			}
		case "reset":
			if seenReset {
				return p.errf(t.line, "reset is declared twice")
			}
			seenReset = true
			p.next()
			if err := p.reset(); err != nil {
				return err
			}
		case "input", "output":
			p.next()
			if err := p.ports(t); err != nil {
				return err
			}
		case "ghost":
			p.next()
			if err := p.ghost(t.line); err != nil {
				return err
			}
		case "reference":
			p.next()
			if err := p.reference(t.line); err != nil {
				return err
			}
		case "requires", "ensures", "invariant", "cover":
			p.next()
			if err := p.clause(t); err != nil {
				return err
			}
		case "use":
			p.next()
			if err := p.use(t.line); err != nil {
				return err
			}
		default:
			return p.errf(t.line, "unknown declaration %q (expected clock, reset, input, output, ghost, reference, use, requires, ensures, invariant or cover)", t.text)
		}
	}
	if t := p.peek(); t.kind != tEOF {
		return p.errf(t.line, "text after the end of the contract")
	}
	if !seenClock {
		return p.errf(p.c.Line, "declare the clock (`clock clk;`, or `clock none;` for a module without one)")
	}
	if !seenReset {
		return p.errf(p.c.Line, "declare the reset (`reset rst;`, `reset rst_n active_low;` or `reset none;`)")
	}
	return nil
}

func (p *parser) clock() error {
	t := p.next()
	if t.kind != tIdent {
		return p.errf(t.line, "expected a clock port name or none")
	}
	if t.text != "none" {
		if !identRe.MatchString(t.text) || reserved[t.text] {
			return p.errf(t.line, "bad clock name %q", t.text)
		}
		p.c.Clock = t.text
	}
	_, err := p.expectOp(";")
	return err
}

func (p *parser) reset() error {
	t := p.next()
	if t.kind != tIdent {
		return p.errf(t.line, "expected a reset port name or none")
	}
	if t.text != "none" {
		if !identRe.MatchString(t.text) || reserved[t.text] {
			return p.errf(t.line, "bad reset name %q", t.text)
		}
		p.c.Reset = t.text
		if n := p.peek(); n.kind == tIdent {
			p.next()
			switch n.text {
			case "active_high":
			case "active_low":
				p.c.ResetLow = true
			default:
				return p.errf(n.line, "expected active_high or active_low, found %q", n.text)
			}
		}
	}
	_, err := p.expectOp(";")
	return err
}

func (p *parser) rangeDecl() (msb, lsb int, err error) {
	if t := p.peek(); !(t.kind == tOp && t.text == "[") {
		return 0, 0, nil
	}
	p.next()
	m := p.next()
	if _, err := p.expectOp(":"); err != nil {
		return 0, 0, err
	}
	l := p.next()
	if _, err := p.expectOp("]"); err != nil {
		return 0, 0, err
	}
	msb, err1 := strconv.Atoi(m.text)
	lsb, err2 := strconv.Atoi(l.text)
	if m.kind != tNumber || l.kind != tNumber || err1 != nil || err2 != nil || msb < 0 || lsb < 0 {
		return 0, 0, p.errf(m.line, "a range must be two plain numbers, like [7:0]")
	}
	w := msb - lsb
	if w < 0 {
		w = -w
	}
	if w+1 > maxWidth {
		return 0, 0, p.errf(m.line, "widths above %d bits are not supported", maxWidth)
	}
	return msb, lsb, nil
}

func (p *parser) ports(kw token) error {
	dir := In
	if kw.text == "output" {
		dir = Out
	}
	msb, lsb, err := p.rangeDecl()
	if err != nil {
		return err
	}
	for {
		n, err := p.name("port")
		if err != nil {
			return err
		}
		p.c.Ports = append(p.c.Ports, Port{Name: n.text, Dir: dir, MSB: msb, LSB: lsb, Line: n.line})
		t := p.next()
		if t.kind == tOp && t.text == ";" {
			return nil
		}
		if !(t.kind == tOp && t.text == ",") {
			return p.errf(t.line, "expected , or ; after a port name, found %s", t)
		}
	}
}

// until collects tokens up to the stop operator at depth 0.
func (p *parser) until(stop string) ([]token, error) {
	var out []token
	depth := 0
	for {
		t := p.peek()
		if t.kind == tEOF {
			return nil, p.errf(t.line, "missing %q", stop)
		}
		if t.kind == tOp {
			if depth == 0 && t.text == stop {
				p.next()
				return out, nil
			}
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth < 0 {
					return nil, p.errf(t.line, "unbalanced %q", t.text)
				}
			}
		}
		out = append(out, p.next())
	}
}

func (p *parser) ghost(line int) error {
	msb, lsb, err := p.rangeDecl()
	if err != nil {
		return err
	}
	n, err := p.name("ghost")
	if err != nil {
		return err
	}
	g := Ghost{Name: n.text, MSB: msb, LSB: lsb, Line: n.line}
	if _, err := p.expectOp("{"); err != nil {
		return err
	}
	if err := p.expectWord("reset"); err != nil {
		return err
	}
	rt, err := p.until(";")
	if err != nil {
		return err
	}
	if err := p.expectWord("next"); err != nil {
		return err
	}
	nt, err := p.until(";")
	if err != nil {
		return err
	}
	if _, err := p.expectOp("}"); err != nil {
		return err
	}
	// Names are checked after the whole contract is read, so keep tokens.
	p.c.Ghosts = append(p.c.Ghosts, g)
	p.pending = append(p.pending, pendingExpr{ghost: len(p.c.Ghosts) - 1, reset: rt, next: nt, line: line})
	return nil
}

func (p *parser) reference(line int) error {
	n, err := p.name("reference module")
	if err != nil {
		return err
	}
	if err := p.expectWord("in"); err != nil {
		return err
	}
	f := p.next()
	if f.kind != tString || !fileRe.MatchString(f.text) {
		return p.errf(f.line, `expected a file name in quotes, like "mul8_ref.sv"`)
	}
	if _, err := p.expectOp(";"); err != nil {
		return err
	}
	p.c.Refs = append(p.c.Refs, Reference{Module: n.text, File: f.text, Line: line})
	return nil
}

// File names a contract may point at: plain names in the same folder.
var fileRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*\.(sv|v|svc)$`)

func (p *parser) clause(kw token) error {
	n, err := p.name("clause")
	if err != nil {
		return err
	}
	open, err := p.expectOp("{")
	if err != nil {
		return err
	}
	body, err := p.until("}")
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return p.errf(n.line, "clause %s is empty", n.text)
	}
	kind := map[string]Kind{"requires": Requires, "ensures": Ensures, "invariant": Invariant, "cover": Cover}[kw.text]
	src := strings.Join(strings.Fields(p.src[open.end:p.toks[p.i-1].pos]), " ")
	p.c.Clauses = append(p.c.Clauses, Clause{Kind: kind, Name: n.text, Source: src, Line: kw.line})
	p.pending = append(p.pending, pendingExpr{ghost: -1, clause: len(p.c.Clauses) - 1, body: body, line: kw.line})
	return nil
}

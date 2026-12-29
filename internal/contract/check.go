package contract

import (
	"strconv"
	"strings"
)

// check validates names and lowers every expression to SystemVerilog.
func (p *parser) check() error {
	c := p.c
	names := map[string]string{}
	add := func(name, what string, line int) error {
		if prev, ok := names[name]; ok {
			return p.errf(line, "%q is already used as a %s", name, prev)
		}
		names[name] = what
		return nil
	}
	outputs := 0
	for _, port := range c.Ports {
		if err := add(port.Name, "port", port.Line); err != nil {
			return err
		}
		if port.Dir == Out {
			outputs++
		}
	}
	if outputs == 0 {
		return p.errf(c.Line, "the contract declares no outputs")
	}
	for _, special := range []struct{ name, what string }{{c.Clock, "clock"}, {c.Reset, "reset"}} {
		if special.name == "" {
			continue
		}
		port, ok := c.Port(special.name)
		if !ok || port.Dir != In || port.Width() != 1 {
			return p.errf(c.Line, "the %s %q must be declared as a 1-bit input", special.what, special.name)
		}
	}
	for _, g := range c.Ghosts {
		if err := add(g.Name, "ghost", g.Line); err != nil {
			return err
		}
	}
	for _, r := range c.Refs {
		if r.Module == c.Module {
			return p.errf(r.Line, "the reference model must be a different module")
		}
		if err := add(r.Module, "reference", r.Line); err != nil {
			return err
		}
	}
	clauseNames := map[string]bool{}
	for _, cl := range c.Clauses {
		if clauseNames[cl.Name] {
			return p.errf(cl.Line, "clause name %q is used twice", cl.Name)
		}
		clauseNames[cl.Name] = true
		if _, ok := names[cl.Name]; ok {
			return p.errf(cl.Line, "clause name %q is also a %s", cl.Name, names[cl.Name])
		}
	}
	signals := map[string]bool{}
	for n, what := range names {
		if what == "port" || what == "ghost" {
			signals[n] = true
		}
	}
	for _, pe := range p.pending {
		if pe.ghost >= 0 {
			g := &c.Ghosts[pe.ghost]
			r, err := p.lower(pe.reset, signals, false, pe.line)
			if err != nil {
				return err
			}
			for _, t := range pe.reset {
				if t.kind == tIdent {
					return p.errf(pe.line, "ghost %s: the reset value must be a constant", g.Name)
				}
			}
			n, err := p.lower(pe.next, signals, true, pe.line)
			if err != nil {
				return err
			}
			g.Reset, g.Next = r, n
			continue
		}
		if err := p.lowerClause(&c.Clauses[pe.clause], pe.body, signals); err != nil {
			return err
		}
	}
	return nil
}

// split finds the one top-level operator among ops, if any.
func split(body []token, ops ...string) (int, string, int) {
	depth, at, op, count := 0, -1, "", 0
	for i, t := range body {
		if t.kind != tOp {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		default:
			if depth == 0 {
				for _, o := range ops {
					if t.text == o {
						if at < 0 {
							at, op = i, o
						}
						count++
					}
				}
			}
		}
	}
	return at, op, count
}

func (p *parser) lowerClause(cl *Clause, body []token, signals map[string]bool) error {
	line := cl.Line
	if body[0].kind == tIdent && body[0].text == "equiv" {
		return p.lowerEquiv(cl, body)
	}
	at, op, count := split(body, "->", "=>", "~>")
	if count > 1 {
		return p.errf(line, "clause %s: use one of ->, => or ~> once; put the rest in brackets", cl.Name)
	}
	if at < 0 {
		cl.Form = Always
		e, err := p.lower(body, signals, true, line)
		cl.Cons = e
		return err
	}
	if cl.Kind == Cover {
		return p.errf(line, "cover %s: a cover is a plain condition, without ->, => or ~>", cl.Name)
	}
	ante, cons := body[:at], body[at+1:]
	if len(ante) == 0 || len(cons) == 0 {
		return p.errf(line, "clause %s: %s needs a condition on both sides", cl.Name, op)
	}
	switch op {
	case "->":
		cl.Form = Implies
	case "=>":
		cl.Form = Next
		if len(ante) == 1 && ante[0].kind == tIdent && ante[0].text == "reset" {
			if p.c.Reset == "" {
				return p.errf(line, "clause %s: `reset =>` needs a declared reset", cl.Name)
			}
			cl.Form = AfterReset
		}
	case "~>":
		cl.Form = Within
		if len(cons) < 3 || cons[len(cons)-2].text != "within" || cons[len(cons)-1].kind != tNumber {
			return p.errf(line, "clause %s: write `A ~> B within N`", cl.Name)
		}
		n, err := strconv.Atoi(cons[len(cons)-1].text)
		if err != nil || n < 1 || n > maxWithin {
			return p.errf(line, "clause %s: N must be a plain number from 1 to %d", cl.Name, maxWithin)
		}
		cl.N = n
		cons = cons[:len(cons)-2]
		if len(cons) == 0 {
			return p.errf(line, "clause %s: ~> needs a condition on both sides", cl.Name)
		}
	}
	var err error
	if cl.Form != AfterReset {
		// old() is not allowed on the left of => because the left side is
		// already one cycle in the past there.
		cl.Ante, err = p.lower(ante, signals, op != "=>", line)
		if err != nil {
			return err
		}
	}
	cl.Cons, err = p.lower(cons, signals, true, line)
	return err
}

func (p *parser) lowerEquiv(cl *Clause, body []token) error {
	line := cl.Line
	if cl.Kind != Ensures {
		return p.errf(line, "%s: equiv can only be used in ensures", cl.Name)
	}
	if len(body) < 2 || body[1].kind != tIdent {
		return p.errf(line, "%s: write `equiv <reference module>` or `equiv <reference> on a, b`", cl.Name)
	}
	if _, ok := p.c.Ref(body[1].text); !ok {
		return p.errf(line, "%s: %q is not declared with `reference %s in \"file.sv\";`", cl.Name, body[1].text, body[1].text)
	}
	cl.Form, cl.Ref = Equiv, body[1].text
	rest := body[2:]
	if len(rest) == 0 {
		for _, port := range p.c.Ports {
			if port.Dir == Out {
				cl.On = append(cl.On, port.Name)
			}
		}
		return nil
	}
	if rest[0].text != "on" || len(rest) < 2 {
		return p.errf(line, "%s: expected `on` and a list of outputs", cl.Name)
	}
	for i, t := range rest[1:] {
		if i%2 == 1 {
			if t.text != "," {
				return p.errf(line, "%s: separate outputs with commas", cl.Name)
			}
			continue
		}
		port, ok := p.c.Port(t.text)
		if !ok || port.Dir != Out {
			return p.errf(line, "%s: %q is not an output", cl.Name, t.text)
		}
		cl.On = append(cl.On, t.text)
	}
	if len(rest[1:])%2 == 0 {
		return p.errf(line, "%s: the list of outputs ends with a comma", cl.Name)
	}
	return nil
}

// lower checks an expression and writes it as SystemVerilog. Only declared
// signals, numbers, the allowed functions and expression operators pass, so
// a contract can never inject a statement into the generated code.
func (p *parser) lower(ts []token, signals map[string]bool, allowOld bool, line int) (string, error) {
	if len(ts) == 0 {
		return "", p.errf(line, "empty expression")
	}
	var b strings.Builder
	depth := 0
	for i, t := range ts {
		out := t.text
		switch t.kind {
		case tString:
			return "", p.errf(t.line, "strings are not allowed in expressions")
		case tNumber:
		case tIdent:
			if fn, ok := allowedFuncs[t.text]; ok {
				if i+1 >= len(ts) || ts[i+1].text != "(" {
					return "", p.errf(t.line, "%s must be called with brackets, like %s(x)", t.text, t.text)
				}
				if t.text == "old" && !allowOld {
					return "", p.errf(t.line, "old() cannot be used here (on the left of => it is already the previous cycle)")
				}
				out = fn
			} else if t.text == "reset" {
				return "", p.errf(t.line, "`reset` can only be used as `reset => ...`; name the reset port instead")
			} else if !signals[t.text] {
				return "", p.errf(t.line, "unknown name %q (declare it as a port or ghost)", t.text)
			}
		case tOp:
			if !exprOps[t.text] {
				return "", p.errf(t.line, "%q is not allowed in an expression", t.text)
			}
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth < 0 {
					return "", p.errf(t.line, "unbalanced %q", t.text)
				}
			}
		}
		if i > 0 && needsSpace(ts[i-1], t) {
			b.WriteByte(' ')
		}
		b.WriteString(out)
	}
	if depth != 0 {
		return "", p.errf(line, "unbalanced brackets")
	}
	return b.String(), nil
}

func needsSpace(prev, cur token) bool {
	if prev.kind == tOp && (prev.text == "(" || prev.text == "[" || prev.text == "{" || prev.text == "!" || prev.text == "~") {
		return false
	}
	if cur.kind == tOp && (cur.text == ")" || cur.text == "]" || cur.text == "}" || cur.text == ",") {
		return false
	}
	if cur.kind == tOp && (cur.text == "(" || cur.text == "[") && prev.kind == tIdent {
		return false
	}
	return true
}

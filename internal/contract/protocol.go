package contract

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// Role is which side of an interface a module plays.
type Role string

const (
	Manager     Role = "manager"     // starts transfers (AXI master)
	Subordinate Role = "subordinate" // answers them (AXI slave)
)

func (r Role) other() Role {
	if r == Manager {
		return Subordinate
	}
	return Manager
}

// PSignal is one signal of a protocol, named without the port prefix.
type PSignal struct {
	Name     string
	From     Role // the side that drives it
	Sized    bool // the width is fixed by the protocol
	MSB, LSB int
	Optional bool
	Line     int
}

// PRule is one rule of a protocol. The side named in By promises it: that
// side's contract ensures it, the other side's contract requires it.
type PRule struct {
	Name   string
	By     Role
	Cover  bool // a cover, kept for both sides
	Source string
	body   []token
	Line   int
}

type pGhost struct {
	Ghost
	reset, next []token
}

// Protocol is a reusable interface contract, such as AXI4-Lite.
type Protocol struct {
	Name    string
	File    string
	Line    int
	Doc     string // first comment line inside the block, if any
	Signals []PSignal
	Rules   []PRule
	ghosts  []pGhost
}

// Signal returns the named signal.
func (p *Protocol) Signal(name string) (PSignal, bool) {
	for _, s := range p.Signals {
		if s.Name == name {
			return s, true
		}
	}
	return PSignal{}, false
}

// Use attaches a protocol to a group of the module's ports.
type Use struct {
	Protocol string
	Role     Role
	Prefix   string
	Line     int
}

//go:embed stdlib/*.svc
var stdlib embed.FS

// Library is the built-in protocol library (AXI4-Lite and AXI4-Stream).
func Library() map[string]*Protocol {
	out := map[string]*Protocol{}
	files, _ := fs.Glob(stdlib, "stdlib/*.svc")
	for _, f := range files {
		raw, err := stdlib.ReadFile(f)
		if err != nil {
			panic(err)
		}
		_, _, ps, err := ParseFile("svcontract:"+strings.TrimPrefix(f, "stdlib/"), string(raw))
		if err != nil {
			panic(fmt.Sprintf("built-in library: %v", err))
		}
		for _, p := range ps {
			out[p.Name] = p
		}
	}
	return out
}

// LibraryNames lists the built-in protocols in order.
func LibraryNames() []string {
	var n []string
	for k := range Library() {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// ParseProtocol reads one `protocol <name> { ... }` block.
func ParseProtocol(file, src string, firstLine int) (*Protocol, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, &Error{File: file, Line: firstLine, Msg: err.Error()}
	}
	for i := range toks {
		toks[i].line += firstLine - 1
	}
	p := &parser{src: src, toks: toks, c: &Contract{File: file}}
	pr := &Protocol{File: file}
	if err := p.protocol(pr); err != nil {
		return nil, err
	}
	if lines := strings.SplitN(src, "\n", 3); len(lines) > 1 {
		if l := strings.TrimSpace(lines[1]); strings.HasPrefix(l, "//") {
			pr.Doc = strings.TrimSpace(strings.TrimPrefix(l, "//"))
		}
	}
	return pr, nil
}

func (p *parser) role() (Role, error) {
	t := p.next()
	switch t.text {
	case "manager":
		return Manager, nil
	case "subordinate":
		return Subordinate, nil
	}
	return "", p.errf(t.line, "expected manager or subordinate, found %s", t)
}

func (p *parser) protocol(pr *Protocol) error {
	if err := p.expectWord("protocol"); err != nil {
		return err
	}
	name, err := p.name("protocol")
	if err != nil {
		return err
	}
	pr.Name, pr.Line = name.text, name.line
	if _, err := p.expectOp("{"); err != nil {
		return err
	}
	seen := map[string]string{}
	add := func(n token, what string) error {
		if prev, ok := seen[n.text]; ok {
			return p.errf(n.line, "%q is already used as a %s", n.text, prev)
		}
		seen[n.text] = what
		return nil
	}
	for {
		t := p.peek()
		if t.kind == tOp && t.text == "}" {
			p.next()
			break
		}
		switch t.text {
		case "signal", "optional":
			p.next()
			opt := t.text == "optional"
			if opt {
				if err := p.expectWord("signal"); err != nil {
					return err
				}
			}
			sized := false
			if n := p.peek(); n.kind == tOp && n.text == "[" {
				sized = true
			}
			msb, lsb, err := p.rangeDecl()
			if err != nil {
				return err
			}
			n, err := p.name("signal")
			if err != nil {
				return err
			}
			if err := add(n, "signal"); err != nil {
				return err
			}
			if err := p.expectWord("from"); err != nil {
				return err
			}
			r, err := p.role()
			if err != nil {
				return err
			}
			if _, err := p.expectOp(";"); err != nil {
				return err
			}
			pr.Signals = append(pr.Signals, PSignal{Name: n.text, From: r, Sized: sized, MSB: msb, LSB: lsb, Optional: opt, Line: n.line})
		case "ghost":
			p.next()
			before := len(p.c.Ghosts)
			if err := p.ghost(t.line); err != nil {
				return err
			}
			g := p.c.Ghosts[before]
			pe := p.pending[len(p.pending)-1]
			if err := add(token{text: g.Name, line: g.Line}, "ghost"); err != nil {
				return err
			}
			pr.ghosts = append(pr.ghosts, pGhost{Ghost: g, reset: pe.reset, next: pe.next})
		case "rule", "cover":
			p.next()
			n, err := p.name("rule")
			if err != nil {
				return err
			}
			if err := add(n, t.text); err != nil {
				return err
			}
			rule := PRule{Name: n.text, Cover: t.text == "cover", Line: n.line}
			if !rule.Cover {
				if err := p.expectWord("by"); err != nil {
					return err
				}
				if rule.By, err = p.role(); err != nil {
					return err
				}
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
				return p.errf(n.line, "rule %s is empty", n.text)
			}
			rule.body = body
			rule.Source = strings.Join(strings.Fields(p.src[open.end:p.toks[p.i-1].pos]), " ")
			pr.Rules = append(pr.Rules, rule)
		default:
			return p.errf(t.line, "unknown declaration %q in a protocol (expected signal, optional signal, ghost, rule or cover)", t.text)
		}
	}
	if t := p.peek(); t.kind != tEOF {
		return p.errf(t.line, "text after the end of the protocol")
	}
	// Every name a rule or ghost uses must be the protocol's own.
	check := func(ts []token, line int) error {
		for _, t := range ts {
			if t.kind != tIdent || allowedFuncs[t.text] != "" || t.text == "reset" {
				continue
			}
			if _, ok := seen[t.text]; !ok {
				return p.errf(t.line, "protocol %s: unknown name %q", pr.Name, t.text)
			}
		}
		return nil
	}
	for _, r := range pr.Rules {
		if err := check(r.body, r.Line); err != nil {
			return err
		}
	}
	for _, g := range pr.ghosts {
		if err := check(g.next, g.Line); err != nil {
			return err
		}
		for _, t := range g.next {
			if s, ok := pr.Signal(t.text); ok && s.Optional {
				return p.errf(g.Line, "ghost %s cannot use the optional signal %s", g.Name, s.Name)
			}
		}
	}
	return nil
}

// use reads `use <protocol> as <role> on <prefix>;` inside a contract.
func (p *parser) use(line int) error {
	n, err := p.name("protocol")
	if err != nil {
		return err
	}
	if err := p.expectWord("as"); err != nil {
		return err
	}
	r, err := p.role()
	if err != nil {
		return err
	}
	if err := p.expectWord("on"); err != nil {
		return err
	}
	pre := p.next()
	if pre.kind != tIdent || !identRe.MatchString(pre.text) || strings.HasPrefix(pre.text, "svc_") {
		return p.errf(pre.line, "expected a port prefix such as s_axil_, found %s", pre)
	}
	if _, err := p.expectOp(";"); err != nil {
		return err
	}
	for _, u := range p.c.Uses {
		if u.Prefix == pre.text {
			return p.errf(line, "the prefix %s is used twice", pre.text)
		}
	}
	p.c.Uses = append(p.c.Uses, Use{Protocol: n.text, Role: r, Prefix: pre.text, Line: line})
	return nil
}

// UseProtocols gives the contract the protocols its project defines, on top
// of the built-in library.
func (c *Contract) UseProtocols(ps map[string]*Protocol) { c.protocols = ps }

// expand turns every `use` into ghosts and clauses, before names are checked.
func (p *parser) expand() error {
	c := p.c
	if len(c.Uses) == 0 {
		return nil
	}
	lib := Library()
	for k, v := range c.protocols {
		lib[k] = v
	}
	for _, u := range c.Uses {
		pr, ok := lib[u.Protocol]
		if !ok {
			return p.errf(u.Line, "unknown protocol %q (built in: %s)", u.Protocol, strings.Join(LibraryNames(), ", "))
		}
		present := map[string]bool{}
		for _, s := range pr.Signals {
			port, ok := c.Port(u.Prefix + s.Name)
			if !ok {
				if s.Optional {
					continue
				}
				return p.errf(u.Line, "%s as %s on %s: the module has no port %s", pr.Name, u.Role, u.Prefix, u.Prefix+s.Name)
			}
			want := In
			if s.From == u.Role {
				want = Out
			}
			if port.Dir != want {
				return p.errf(u.Line, "%s as %s: %s is driven by the %s, so it must be an %s of this module", pr.Name, u.Role, port.Name, s.From, want)
			}
			if s.Sized && port.Width() != (Port{MSB: s.MSB, LSB: s.LSB}).Width() {
				return p.errf(u.Line, "%s: %s must be %d bits, the module's is %d", pr.Name, port.Name, (Port{MSB: s.MSB, LSB: s.LSB}).Width(), port.Width())
			}
			present[s.Name] = true
		}
		local := map[string]bool{}
		for _, g := range pr.ghosts {
			local[g.Name] = true
		}
		rename := func(ts []token) ([]token, bool) {
			out := make([]token, len(ts))
			for i, t := range ts {
				t.line = u.Line
				if t.kind == tIdent {
					if s, ok := pr.Signal(t.text); ok {
						if !present[s.Name] {
							return nil, false
						}
						t.text = u.Prefix + t.text
					} else if local[t.text] {
						t.text = u.Prefix + t.text
					}
				}
				out[i] = t
			}
			return out, true
		}
		text := func(ts []token) string {
			var parts []string
			for _, t := range ts {
				parts = append(parts, t.text)
			}
			return strings.Join(parts, " ")
		}
		from := fmt.Sprintf("%s as %s on %s", pr.Name, u.Role, u.Prefix)
		for _, g := range pr.ghosts {
			rs, _ := rename(g.reset)
			ns, _ := rename(g.next)
			ng := g.Ghost
			ng.Name, ng.Line = u.Prefix+g.Name, u.Line
			c.Ghosts = append(c.Ghosts, ng)
			p.pending = append(p.pending, pendingExpr{ghost: len(c.Ghosts) - 1, reset: rs, next: ns, line: u.Line})
		}
		for _, r := range pr.Rules {
			body, ok := rename(r.body)
			if !ok {
				continue // uses an optional signal the module does not have
			}
			kind := Requires
			switch {
			case r.Cover:
				kind = Cover
			case r.By == u.Role:
				kind = Ensures
			}
			c.Clauses = append(c.Clauses, Clause{Kind: kind, Name: u.Prefix + r.Name, Source: text(body), Line: u.Line, From: from})
			p.pending = append(p.pending, pendingExpr{ghost: -1, clause: len(c.Clauses) - 1, body: body, line: u.Line})
		}
	}
	return nil
}

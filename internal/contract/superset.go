package contract

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The language is a superset of SystemVerilog, the way TypeScript is of
// JavaScript: a .svc file is SystemVerilog plus top-level `contract <module>
// { ... }` blocks. A plain .sv file is a valid .svc file with no contracts.

// Block is one contract block found in a file.
type Block struct {
	Kind      string // "contract" or "protocol"
	Src       string
	FirstLine int
}

// blank keeps newlines and replaces everything else with spaces, so line
// numbers in the stripped file match the source.
func blank(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c != '\n' {
			b[i] = ' '
		}
	}
	return string(b)
}

// maskComments returns src with comments and strings blanked, same length.
func maskComments(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); {
		switch {
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				b[i] = ' '
				i++
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			for i < len(b) && !(b[i] == '*' && i+1 < len(b) && b[i+1] == '/') {
				if b[i] != '\n' {
					b[i] = ' '
				}
				i++
			}
			for k := 0; k < 2 && i < len(b); k++ {
				b[i] = ' '
				i++
			}
		case b[i] == '"':
			b[i] = ' '
			i++
			for i < len(b) && b[i] != '"' && b[i] != '\n' {
				if b[i] == '\\' && i+1 < len(b) {
					b[i] = ' '
					i++
				}
				b[i] = ' '
				i++
			}
			if i < len(b) && b[i] == '"' {
				b[i] = ' '
				i++
			}
		default:
			i++
		}
	}
	return string(b)
}

var wordRe = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

var openers = map[string]string{
	"module": "endmodule", "macromodule": "endmodule", "interface": "endinterface", "package": "endpackage",
	"program": "endprogram", "class": "endclass", "checker": "endchecker", "config": "endconfig",
	"primitive": "endprimitive",
}

// Split separates a .svc file into plain SystemVerilog (contracts blanked out,
// line numbers kept) and its contract blocks.
func Split(src string) (sv string, blocks []Block, err error) {
	masked := maskComments(src)
	out := []byte(src)
	var stack []string
	locs := wordRe.FindAllStringIndex(masked, -1)
	skipUntil := 0
	for _, loc := range locs {
		if loc[0] < skipUntil {
			continue
		}
		w := masked[loc[0]:loc[1]]
		if loc[0] > 0 && (isLetter(masked[loc[0]-1]) || isDigit(masked[loc[0]-1]) || masked[loc[0]-1] == '_' || masked[loc[0]-1] == '`' || masked[loc[0]-1] == '\'') {
			continue
		}
		if end, ok := openers[w]; ok {
			stack = append(stack, end)
			continue
		}
		if len(stack) > 0 && w == stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
			continue
		}
		if (w != "contract" && w != "protocol") || len(stack) > 0 {
			continue
		}
		open := strings.IndexByte(masked[loc[1]:], '{')
		if open < 0 {
			return "", nil, fmt.Errorf("line %d: %s has no {", lineAt(src, loc[0]), w)
		}
		depth, end := 0, -1
		for i := loc[1] + open; i < len(masked); i++ {
			if masked[i] == '{' {
				depth++
			} else if masked[i] == '}' {
				depth--
				if depth == 0 {
					end = i + 1
					break
				}
			}
		}
		if end < 0 {
			return "", nil, fmt.Errorf("line %d: %s is not closed with }", lineAt(src, loc[0]), w)
		}
		blocks = append(blocks, Block{Kind: w, Src: src[loc[0]:end], FirstLine: lineAt(src, loc[0])})
		copy(out[loc[0]:end], blank(src[loc[0]:end]))
		skipUntil = end
	}
	return string(out), blocks, nil
}

func lineAt(s string, off int) int { return strings.Count(s[:off], "\n") + 1 }

// ParseFile reads every contract and protocol in a .svc file and returns the
// plain SystemVerilog that remains.
func ParseFile(file, src string) (string, []*Contract, []*Protocol, error) {
	sv, blocks, err := Split(src)
	if err != nil {
		return "", nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	var cs []*Contract
	var ps []*Protocol
	for _, b := range blocks {
		if b.Kind == "protocol" {
			pr, err := ParseProtocol(file, b.Src, b.FirstLine)
			if err != nil {
				return "", nil, nil, err
			}
			ps = append(ps, pr)
			continue
		}
		c, err := Parse(file, b.Src, b.FirstLine)
		if err != nil {
			return "", nil, nil, err
		}
		cs = append(cs, c)
	}
	return sv, cs, ps, nil
}

// Modules lists the modules a SystemVerilog file defines.
func Modules(sv string) []string {
	var out []string
	for _, m := range moduleRe.FindAllStringSubmatch(maskComments(sv), -1) {
		out = append(out, m[2])
	}
	return out
}

var moduleRe = regexp.MustCompile(`(?m)(^|[^A-Za-z0-9_$])(?:macro)?module\s+(?:automatic\s+|static\s+)?([A-Za-z_][A-Za-z0-9_$]*)`)

// HeaderPorts reads the ANSI port list of a module. It understands the usual
// `input logic [7:0] name` forms with number ranges; anything else returns an
// error, and the contract must then list its ports itself.
func HeaderPorts(sv, module string) ([]Port, bool, error) {
	ports, found, err := HeaderOutline(sv, module)
	if err != nil {
		return nil, found, err
	}
	for _, p := range ports {
		if p.Unsized != "" {
			return nil, true, fmt.Errorf("module %s: range %s is not two numbers; list the ports in the contract", module, p.Unsized)
		}
	}
	return ports, found, nil
}

// HeaderOutline is HeaderPorts for headers with ranges it cannot work out,
// such as [W-1:0]: it returns those ports with Unsized set, so that their
// names and directions can still be checked.
func HeaderOutline(sv, module string) ([]Port, bool, error) {
	m := maskComments(sv)
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_$])(?:macro)?module\s+(?:automatic\s+|static\s+)?` + regexp.QuoteMeta(module) + `\b`)
	loc := re.FindStringIndex(m)
	if loc == nil {
		return nil, false, nil
	}
	i := skipSpace(m, loc[1])
	for strings.HasPrefix(m[i:], "import") {
		semi := strings.IndexByte(m[i:], ';')
		if semi < 0 {
			return nil, true, fmt.Errorf("module %s: cannot read its header", module)
		}
		i = skipSpace(m, i+semi+1)
	}
	if i < len(m) && m[i] == '#' {
		i = skipSpace(m, i+1)
		end := matchParen(m, i)
		if end < 0 {
			return nil, true, fmt.Errorf("module %s: cannot read its parameters", module)
		}
		i = skipSpace(m, end)
	}
	if i >= len(m) || m[i] != '(' {
		return nil, true, nil // no ports
	}
	end := matchParen(m, i)
	if end < 0 {
		return nil, true, fmt.Errorf("module %s: port list is not closed", module)
	}
	line := lineAt(sv, i)
	var ports []Port
	dir, msb, lsb, haveDir := In, 0, 0, false
	unsized := ""
	for _, item := range splitTop(m[i+1 : end-1]) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		words := strings.Fields(strings.NewReplacer("[", " [", "]", "] ").Replace(item))
		newDir, newRange := false, false
		var name string
		for k := 0; k < len(words); k++ {
			w := words[k]
			switch {
			case w == "input":
				dir, newDir = In, true
			case w == "output":
				dir, newDir = Out, true
			case w == "inout" || w == "ref":
				return nil, true, fmt.Errorf("module %s: %s ports are not supported; list the ports in the contract", module, w)
			case w == "logic" || w == "wire" || w == "reg" || w == "bit" || w == "var" || w == "signed" || w == "unsigned" || w == "tri":
			case strings.HasPrefix(w, "["):
				r := w
				for !strings.HasSuffix(r, "]") && k+1 < len(words) {
					k++
					r += words[k]
				}
				if name != "" {
					return nil, true, fmt.Errorf("module %s: unpacked port %s is not supported; list the ports in the contract", module, name)
				}
				parts := strings.Split(strings.Trim(r, "[]"), ":")
				if len(parts) != 2 {
					return nil, true, fmt.Errorf("module %s: cannot read range %s", module, r)
				}
				a, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				b, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				if e1 != nil || e2 != nil {
					msb, lsb, unsized, newRange = 0, 0, r, true
					continue
				}
				msb, lsb, unsized, newRange = a, b, "", true
			case identRe.MatchString(w) && name == "":
				name = w
			default:
				return nil, true, fmt.Errorf("module %s: cannot read port %q; list the ports in the contract", module, item)
			}
		}
		if name == "" {
			return nil, true, fmt.Errorf("module %s: cannot read port %q", module, item)
		}
		if newDir {
			haveDir = true
			if !newRange {
				msb, lsb, unsized = 0, 0, ""
			}
		}
		if !haveDir {
			return nil, true, fmt.Errorf("module %s: the header is not ANSI style; list the ports in the contract", module)
		}
		ports = append(ports, Port{Name: name, Dir: dir, MSB: msb, LSB: lsb, Line: line, Unsized: unsized})
	}
	return ports, true, nil
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

// matchParen returns the index after the ) matching the ( at i.
func matchParen(s string, i int) int {
	if i >= len(s) || s[i] != '(' {
		return -1
	}
	depth := 0
	for k := i; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return k + 1
			}
		}
	}
	return -1
}

func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// Bind fills in ports from the module header when the contract lists none,
// and otherwise checks that both agree exactly.
func (c *Contract) Bind(header []Port) error {
	if len(c.Ports) == 0 {
		if len(header) == 0 {
			return &Error{File: c.File, Line: c.Line, Msg: fmt.Sprintf("contract %s lists no ports and the module header gives none", c.Module)}
		}
		c.Ports = header
		return c.finish()
	}
	if header == nil {
		return c.finish()
	}
	if len(header) != len(c.Ports) {
		return &Error{File: c.File, Line: c.Line, Msg: fmt.Sprintf("contract %s has %d ports, the module has %d", c.Module, len(c.Ports), len(header))}
	}
	for _, h := range header {
		p, ok := c.Port(h.Name)
		if !ok {
			return &Error{File: c.File, Line: c.Line, Msg: fmt.Sprintf("module %s has port %s, the contract does not", c.Module, h.Name)}
		}
		if h.Unsized != "" {
			// The proof itself checks this width (gen.WidthCheck).
			if p.Dir != h.Dir {
				return &Error{File: c.File, Line: p.Line, Msg: fmt.Sprintf("port %s is an %s in the contract and an %s in the module", h.Name, p.Dir, h.Dir)}
			}
			continue
		}
		if p.Dir != h.Dir || p.Width() != h.Width() {
			return &Error{File: c.File, Line: p.Line, Msg: fmt.Sprintf("port %s is %s %d bits in the contract and %s %d bits in the module", h.Name, p.Dir, p.Width(), h.Dir, h.Width())}
		}
	}
	return c.finish()
}

// HasPorts says whether the contract lists its own ports.
func (c *Contract) HasPorts() bool { return len(c.Ports) > 0 }

// finish checks names and lowers expressions, once.
func (c *Contract) finish() error {
	if c.parser == nil {
		return nil
	}
	if err := c.parser.expand(); err != nil {
		return err
	}
	err := c.parser.check()
	if err == nil {
		c.parser = nil
	}
	return err
}

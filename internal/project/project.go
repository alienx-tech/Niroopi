// Package project reads a folder of .sv and .svc files and compiles it:
// every contracted module is proved on its own, children first, and a parent
// sees each contracted child only through its contract (assume-guarantee).
package project

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"niroopi/internal/contract"
)

// File is one source file after contracts are taken out.
type File struct {
	Name    string // base name
	Path    string
	SV      string // plain SystemVerilog, contracts blanked out
	Modules []string
	IsRef   bool
}

// Project is everything in one folder.
type Project struct {
	Dir       string
	Files     []*File
	Contracts map[string]*contract.Contract
	Order     []string                      // contracted modules, children first
	Children  map[string][]string           // contracted children each module instantiates
	ModFile   map[string]*File              // where each module is defined
	Protocols map[string]*contract.Protocol // protocols defined in the project's .svc files
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*\.(sv|v|svc)$`)

// Load reads every .sv, .v and .svc file in dir (not sub folders).
func Load(dir string) (*Project, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	p := &Project{Dir: dir, Contracts: map[string]*contract.Contract{}, Children: map[string][]string{}, ModFile: map[string]*File{}, Protocols: map[string]*contract.Protocol{}}
	lib := contract.Library()
	for _, e := range entries {
		n := e.Name()
		ext := filepath.Ext(n)
		if e.IsDir() || (ext != ".sv" && ext != ".v" && ext != ".svc") {
			continue
		}
		if !nameRe.MatchString(n) {
			return nil, fmt.Errorf("%s: use only letters, digits, _ . and - in file names", n)
		}
		raw, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, err
		}
		f := &File{Name: n, Path: filepath.Join(dir, n), SV: string(raw)}
		if ext == ".svc" {
			sv, cs, ps, err := contract.ParseFile(n, string(raw))
			if err != nil {
				return nil, err
			}
			f.SV = sv
			for _, pr := range ps {
				if _, ok := lib[pr.Name]; ok {
					return nil, fmt.Errorf("%s:%d: protocol %s is built in; give yours another name", n, pr.Line, pr.Name)
				}
				if prev, ok := p.Protocols[pr.Name]; ok {
					return nil, fmt.Errorf("%s:%d: protocol %s is also defined in %s", n, pr.Line, pr.Name, prev.File)
				}
				p.Protocols[pr.Name] = pr
			}
			for _, c := range cs {
				if prev, ok := p.Contracts[c.Module]; ok {
					return nil, fmt.Errorf("%s:%d: module %s already has a contract in %s", n, c.Line, c.Module, prev.File)
				}
				p.Contracts[c.Module] = c
			}
		}
		f.Modules = contract.Modules(f.SV)
		for _, m := range f.Modules {
			if prev, ok := p.ModFile[m]; ok {
				return nil, fmt.Errorf("module %s is defined in both %s and %s", m, prev.Name, n)
			}
			p.ModFile[m] = f
		}
		p.Files = append(p.Files, f)
	}
	if len(p.Contracts) == 0 {
		return nil, fmt.Errorf("%s: no contracts found (write them in .svc files)", dir)
	}
	refs := map[string]bool{}
	for _, c := range p.Contracts {
		for _, r := range c.Refs {
			f := p.file(r.File)
			if f == nil {
				return nil, fmt.Errorf("%s:%d: reference file %s is not in %s", c.File, r.Line, r.File, dir)
			}
			if p.ModFile[r.Module] != f {
				return nil, fmt.Errorf("%s:%d: %s does not define module %s", c.File, r.Line, r.File, r.Module)
			}
			f.IsRef = true
			refs[r.Module] = true
		}
	}
	for _, name := range sortedKeys(p.Contracts) {
		c := p.Contracts[name]
		f := p.ModFile[name]
		var header []contract.Port
		if f != nil {
			if f.IsRef {
				return nil, fmt.Errorf("module %s is used as a reference model and also has a contract", name)
			}
			hp, found, err := contract.HeaderPorts(f.SV, name)
			if err != nil && !c.HasPorts() {
				return nil, fmt.Errorf("%s: %v", f.Name, err)
			}
			if err != nil {
				// The contract lists its ports. Check what the header does give.
				hp, found, err = contract.HeaderOutline(f.SV, name)
			}
			if err == nil && found {
				header = hp
				if header == nil {
					header = []contract.Port{}
				}
			}
		}
		c.UseProtocols(p.Protocols)
		if err := c.Bind(header); err != nil {
			return nil, err
		}
		for _, r := range c.Refs {
			rf := p.ModFile[r.Module]
			rp, found, err := contract.HeaderPorts(rf.SV, r.Module)
			if err == nil && found && !samePorts(rp, c.Ports) {
				return nil, fmt.Errorf("%s:%d: reference %s must have exactly the ports of %s", c.File, r.Line, r.Module, name)
			}
		}
	}
	for _, f := range p.Files {
		if err := checkRTL(f); err != nil {
			return nil, err
		}
	}
	for name := range p.Contracts {
		f := p.ModFile[name]
		if f == nil {
			continue
		}
		body := moduleBody(f.SV, name)
		for child := range p.Contracts {
			if child != name && instantiates(body, child) {
				p.Children[name] = append(p.Children[name], child)
			}
		}
		sort.Strings(p.Children[name])
	}
	order, err := topo(p)
	if err != nil {
		return nil, err
	}
	p.Order = order
	return p, nil
}

// used says whether another contracted module instantiates this one.
func (p *Project) used(name string) bool {
	for _, children := range p.Children {
		for _, c := range children {
			if c == name {
				return true
			}
		}
	}
	return false
}

func (p *Project) file(name string) *File {
	for _, f := range p.Files {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func samePorts(a, b []contract.Port) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		found := false
		for _, y := range b {
			if x.Name == y.Name && x.Dir == y.Dir && x.Width() == y.Width() {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func sortedKeys[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Statements that would change what the proof means are not allowed in RTL:
// an assume or restrict would hide inputs, and any* values are free.
var forbiddenRe = regexp.MustCompile(`(^|[^A-Za-z0-9_$])(assume|restrict|\$anyconst|\$anyseq|\$allconst|\$allseq|anyconst|anyseq|allconst|allseq)\b`)

func checkRTL(f *File) error {
	masked := stripComments(f.SV)
	if loc := forbiddenRe.FindStringSubmatchIndex(masked); loc != nil {
		word := masked[loc[4]:loc[5]]
		line := strings.Count(masked[:loc[4]], "\n") + 1
		return fmt.Errorf("%s:%d: %q is not allowed in RTL or reference models; it would change what the proof means (requires belong in the contract)", f.Name, line, word)
	}
	return nil
}

func stripComments(s string) string {
	re := regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|"(?:[^"\\\n]|\\.)*"`)
	return re.ReplaceAllStringFunc(s, func(m string) string {
		b := []byte(m)
		for i := range b {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

func moduleBody(sv, module string) string {
	m := stripComments(sv)
	re := regexp.MustCompile(`(?s)(?:^|[^A-Za-z0-9_$])(?:macro)?module\s+` + regexp.QuoteMeta(module) + `\b(.*?)\bendmodule\b`)
	if s := re.FindStringSubmatch(m); s != nil {
		return s[1]
	}
	return ""
}

func instantiates(body, child string) bool {
	re := regexp.MustCompile(`(?:^|[^A-Za-z0-9_$.'])` + regexp.QuoteMeta(child) + `\s*(?:#\s*\([^;]*?\)\s*)?[A-Za-z_][A-Za-z0-9_$]*\s*(?:\[[^\]]*\]\s*)?\(`)
	return re.MatchString(body)
}

func topo(p *Project) ([]string, error) {
	state := map[string]int{}
	var order []string
	var visit func(string, []string) error
	visit = func(n string, path []string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("modules instantiate each other in a loop: %s", strings.Join(append(path, n), " -> "))
		case 2:
			return nil
		}
		state[n] = 1
		for _, c := range p.Children[n] {
			if err := visit(c, append(path, n)); err != nil {
				return err
			}
		}
		state[n] = 2
		order = append(order, n)
		return nil
	}
	for _, n := range sortedKeys(p.Contracts) {
		if err := visit(n, nil); err != nil {
			return nil, err
		}
	}
	return order, nil
}

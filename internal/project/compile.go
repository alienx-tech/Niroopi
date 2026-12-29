package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"niroopi/internal/contract"
	"niroopi/internal/gen"
	"niroopi/internal/prove"
	"niroopi/internal/report"
)

// Options control a compile.
type Options struct {
	Out        string   // build folder
	Depth      int      // bounded depth and k for k-induction
	CoverDepth int      // how far covers may search
	Solver     string   // SMT solver for smtbmc
	PDR        bool     // retry unclosed proofs with abc pdr
	Abstract   bool     // replace contracted children with their contracts
	Run        bool     // run the proofs (false: generate only)
	Only       []string // modules to prove; others are still generated
	Runner     prove.Runner
}

// Compile lowers every contract and proves it, children first.
func Compile(p *Project, o Options) (*report.Result, error) {
	if o.Depth < 1 {
		o.Depth = 20
	}
	if o.CoverDepth < 1 {
		o.CoverDepth = o.Depth + 10
	}
	if o.Solver == "" {
		o.Solver = "z3"
	}
	res := &report.Result{Depth: o.Depth, Ran: o.Run, Engines: []string{"smtbmc " + o.Solver + " (k-induction)"}}
	if o.PDR {
		res.Engines = append(res.Engines, "abc pdr (for proofs k-induction could not close)")
	}
	if err := os.MkdirAll(o.Out, 0o755); err != nil {
		return nil, err
	}
	proved := map[string]bool{}
	steady := map[string]map[string]bool{}
	for _, name := range p.Order {
		c := p.Contracts[name]
		m := compileModule(p, c, o, proved, steady)
		allProved := m.Error == ""
		for _, g := range m.Goals {
			allProved = allProved && g.Status == report.Proved
		}
		for _, ob := range m.Obligations {
			allProved = allProved && ob.Status == report.Proved
		}
		for _, u := range m.Uses {
			allProved = allProved && (u.AllProved || !u.Abstract)
		}
		proved[name] = allProved
		res.Modules = append(res.Modules, m)
		if errors.Is(errFromModule(m), prove.ErrSetup) {
			return res, errors.New(m.Error)
		}
	}
	res.Tally()
	return res, res.Write(o.Out)
}

func errFromModule(m report.Module) error {
	if strings.HasPrefix(m.Error, prove.ErrSetup.Error()) {
		return prove.ErrSetup
	}
	return nil
}

func wanted(o Options, name string) bool {
	if len(o.Only) == 0 {
		return true
	}
	for _, n := range o.Only {
		if n == name {
			return true
		}
	}
	return false
}

func compileModule(p *Project, c *contract.Contract, o Options, proved map[string]bool, steady map[string]map[string]bool) report.Module {
	work := filepath.Join(o.Out, c.Module)
	m := report.Module{Module: c.Module, Contract: c.File, WorkDir: work}
	for _, cl := range c.Assumptions() {
		m.Requires = append(m.Requires, report.Clause{Kind: "requires", Name: cl.Name, Source: cl.Source, Line: cl.Line, From: cl.From, Status: report.Assumed})
	}
	for _, cl := range c.Goals() {
		m.Goals = append(m.Goals, report.Clause{Kind: cl.Kind.String(), Name: cl.Name, Source: cl.Source, Line: cl.Line, From: cl.From, Status: report.NotRun})
	}
	for _, cl := range c.Covers() {
		m.Covers = append(m.Covers, report.Clause{Kind: "cover", Name: cl.Name, Source: cl.Source, Line: cl.Line, From: cl.From, Status: report.NotRun})
	}
	m.Satisfiable = report.Clause{Kind: "cover", Name: gen.SatisfiableClause, Source: fmt.Sprintf("%d cycles out of reset meet every requires", gen.SatisfiableSteps(o.Depth)), Status: report.NotRun}
	f := p.ModFile[c.Module]
	if f == nil {
		m.Error = "no RTL defines module " + c.Module + " (the contract is checked, but there is nothing to prove yet)"
		return m
	}
	m.RTL = f.Name
	if err := os.RemoveAll(work); err != nil {
		m.Error = err.Error()
		return m
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		m.Error = err.Error()
		return m
	}
	// Children with contracts are replaced by stubs when abstracting.
	stubbed := map[string]bool{}
	for _, child := range p.Children[c.Module] {
		m.Uses = append(m.Uses, report.Use{Module: child, Abstract: o.Abstract, AllProved: proved[child]})
		if o.Abstract {
			stubbed[child] = true
		}
	}
	labels := map[string]map[int]gen.Label{}
	var files []string
	write := func(name, src string) error {
		files = append(files, name)
		return os.WriteFile(filepath.Join(work, name), []byte(src), 0o644)
	}
	for _, sf := range p.Files {
		skip := false
		for child := range stubbed {
			if p.ModFile[child] == sf {
				skip = true
			}
		}
		if skip {
			continue
		}
		name := strings.TrimSuffix(sf.Name, ".svc")
		if strings.HasSuffix(sf.Name, ".svc") {
			name += ".sv"
			if p.file(name) != nil {
				name = strings.TrimSuffix(sf.Name, ".svc") + "_lowered.sv"
			}
		}
		if err := write(name, sf.SV); err != nil {
			m.Error = err.Error()
			return m
		}
	}
	var tasks []gen.Task
	for child := range stubbed {
		cc := p.Contracts[child]
		st := gen.StubModule(cc, o.Depth, steady[child])
		labels[st.Name] = st.Lines
		if err := write(st.Name, st.Src); err != nil {
			m.Error = err.Error()
			return m
		}
		for i, cl := range cc.Assumptions() {
			name := fmt.Sprintf("o_%s_%d", child, i)
			tasks = append(tasks, gen.Task{Name: name, Mode: "prove", Define: gen.ObligationDefine(child, i), Also: []string{gen.FirstBreakDefine}, Label: gen.Label{Role: "obligation", Module: child, Clause: cl.Name}})
			m.Obligations = append(m.Obligations, report.Clause{Kind: "requires", Name: child + "." + cl.Name, Source: cl.Source, Line: cl.Line, From: cl.From, Status: report.NotRun})
		}
	}
	sort.Slice(m.Obligations, func(i, j int) bool { return m.Obligations[i].Name < m.Obligations[j].Name })
	chk := gen.Checker(c, o.Depth)
	labels[chk.Name] = chk.Lines
	top := gen.Top(c)
	for _, l := range []gen.Lowered{chk, top} {
		if err := write(l.Name, l.Src); err != nil {
			m.Error = err.Error()
			return m
		}
	}
	for i, cl := range c.Goals() {
		tasks = append(tasks, gen.Task{Name: fmt.Sprintf("g%d", i), Mode: "prove", Define: gen.GoalDefine(i), Label: gen.Label{Role: "goal", Module: c.Module, Clause: cl.Name}})
	}
	tasks = append(tasks, gen.Task{Name: "covers", Mode: "cover", Define: gen.CoverDefine})
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Name < tasks[j].Name })
	so := gen.SbyOptions{Depth: o.Depth, CoverDepth: o.CoverDepth, Timeout: int(o.Runner.Timeout / time.Second), Engine: "smtbmc " + o.Solver}
	if err := os.WriteFile(filepath.Join(work, c.Module+".sby"), []byte(gen.Sby(gen.TopName(c.Module), tasks, files, so)), 0o644); err != nil {
		m.Error = err.Error()
		return m
	}
	var proveTasks []gen.Task
	for _, t := range tasks {
		if t.Mode == "prove" {
			proveTasks = append(proveTasks, t)
		}
	}
	so.Engine = "abc pdr"
	if err := os.WriteFile(filepath.Join(work, c.Module+"_pdr.sby"), []byte(gen.Sby(gen.TopName(c.Module), proveTasks, files, so)), 0o644); err != nil {
		m.Error = err.Error()
		return m
	}
	if !o.Run || !wanted(o, c.Module) {
		return m
	}
	var names []string
	for _, t := range tasks {
		names = append(names, t.Name)
	}
	results, out, err := o.Runner.Run(work, c.Module+".sby", names)
	if err != nil {
		m.Error = err.Error()
		if out != "" {
			m.Error += "\n" + lastLines(out, 8)
		}
		return m
	}
	rel := func(trace, base string) string {
		if trace == "" {
			return ""
		}
		return filepath.ToSlash(filepath.Join(c.Module, trace))
	}
	status := map[string]report.Clause{}
	var retry []string
	for _, t := range tasks {
		if t.Mode != "prove" {
			continue
		}
		r := results[t.Name]
		cl := proofClause(r, o.Depth, labels, t.Label)
		cl.Trace = rel(cl.Trace, c.Module)
		status[t.Name] = cl
		if (cl.Status == report.Bounded || cl.Status == report.Unknown) && o.PDR {
			retry = append(retry, t.Name)
		}
	}
	if len(retry) > 0 {
		pdr, out, err := o.Runner.Run(work, c.Module+"_pdr.sby", retry)
		if err != nil {
			for _, t := range retry {
				cl := status[t]
				cl.Detail += "; abc pdr could not run: " + oneLine(err.Error()+" "+lastLines(out, 2))
				status[t] = cl
			}
		} else {
			for _, t := range retry {
				r := pdr[t]
				cl := status[t]
				switch {
				case r.Status == "PASS":
					cl.Status, cl.How, cl.Detail = report.Proved, "abc pdr", ""
				case r.Status == "FAIL" || r.EngineFail:
					if cl.Status == report.Bounded {
						cl.Detail = fmt.Sprintf("a counterexample exists deeper than %d cycles; rerun with a larger --depth to get its waveform", o.Depth)
					} else {
						cl.Detail = "abc pdr found a counterexample; rerun with a larger --timeout to get its waveform"
					}
					cl.Status, cl.How = report.Failed, "abc pdr"
				default:
					cl.Detail += "; abc pdr gave no answer"
				}
				status[t] = cl
			}
		}
	}
	for _, t := range tasks {
		if t.Mode != "prove" {
			continue
		}
		cl := status[t.Name]
		if t.Label.Role == "goal" {
			// Tasks are sorted by name (g10 before g2), so find the goal by
			// its clause name, not by position.
			for i := range m.Goals {
				if m.Goals[i].Name == t.Label.Clause {
					g := &m.Goals[i]
					g.Status, g.How, g.Step, g.Trace, g.Detail = cl.Status, cl.How, cl.Step, cl.Trace, cl.Detail
				}
			}
			continue
		}
		for i := range m.Obligations {
			if m.Obligations[i].Name == t.Label.Module+"."+t.Label.Clause {
				o := &m.Obligations[i]
				o.Status, o.How, o.Step, o.Trace, o.Detail = cl.Status, cl.How, cl.Step, cl.Trace, cl.Detail
			}
		}
	}
	coverResults(&m, results["covers"], labels, c.Module)
	if o.Abstract && p.used(c.Module) && len(c.Assumptions()) > 0 {
		steady[c.Module] = steadyGoals(m, o, so, files, work)
	}
	for i := range m.Obligations {
		ob := &m.Obligations[i]
		if ob.Status != report.Failed {
			continue
		}
		child, _, _ := strings.Cut(ob.Name, ".")
		if names := unsteady(p.Contracts[child], steady[child]); len(names) > 0 {
			if ob.Detail != "" {
				ob.Detail += "; "
			}
			ob.Detail += "these promises of " + child + " are not proved for the cycle in which one of its requires is broken, so they were not relied on there: " + strings.Join(names, ", ")
		}
	}
	return m
}

// steadyGoals finds which proved goals hold even in the cycle that first
// breaks a requires. A parent proving that it meets the requires may rely only
// on those in that cycle. No answer counts as no.
func steadyGoals(m report.Module, o Options, so gen.SbyOptions, files []string, work string) map[string]bool {
	var tasks []gen.Task
	var names []string
	goal := map[string]string{}
	for i, g := range m.Goals {
		if g.Status != report.Proved {
			continue
		}
		t := fmt.Sprintf("s%d", i)
		tasks = append(tasks, gen.Task{Name: t, Mode: "prove", Define: gen.GoalDefine(i), Also: []string{gen.PastOnlyDefine, gen.FirstBreakDefine}})
		names = append(names, t)
		goal[t] = g.Name
	}
	if len(tasks) == 0 {
		return nil
	}
	if !o.PDR {
		so.Engine = "smtbmc " + o.Solver
	}
	file := m.Module + "_steady.sby"
	if err := os.WriteFile(filepath.Join(work, file), []byte(gen.Sby(gen.TopName(m.Module), tasks, files, so)), 0o644); err != nil {
		return nil
	}
	results, _, err := o.Runner.Run(work, file, names)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for t, name := range goal {
		out[name] = results[t].Status == "PASS"
	}
	return out
}

// unsteady lists the goals of c that are not in steady.
func unsteady(c *contract.Contract, steady map[string]bool) []string {
	var out []string
	for _, cl := range c.Goals() {
		if !steady[cl.Name] {
			out = append(out, cl.Name)
		}
	}
	return out
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// proofClause turns one task's result into a clause status.
func proofClause(r prove.TaskResult, depth int, labels map[string]map[int]gen.Label, want gen.Label) report.Clause {
	cl := report.Clause{}
	switch r.Status {
	case "PASS":
		cl.Status, cl.How = report.Proved, fmt.Sprintf("k-induction, k=%d", depth)
	case "FAIL":
		cl.Status, cl.How, cl.Trace, cl.Step = report.Failed, "bounded model check", r.Trace, r.Step
		for _, l := range r.Failed {
			lab, ok := labels[l.File][l.Line]
			if !ok {
				cl.Detail = fmt.Sprintf("the failing check is the RTL's own assertion at %s:%d", l.File, l.Line)
				break
			}
			if lab != want {
				cl.Detail = fmt.Sprintf("failed through %s %s.%s", lab.Role, lab.Module, lab.Clause)
			}
		}
	case "UNKNOWN":
		if r.BasecasePassed {
			cl.Status, cl.How = report.Bounded, fmt.Sprintf("no failure in %d cycles", depth)
			cl.Detail = "k-induction did not close; a helper assertion inside the RTL (under `ifdef FORMAL`) or abc pdr may prove it"
		} else {
			cl.Status, cl.How = report.Unknown, "no answer"
		}
	case "TIMEOUT":
		if r.BasecasePassed {
			cl.Status, cl.How = report.Bounded, fmt.Sprintf("no failure in %d cycles", depth)
			cl.Detail = "k-induction ran out of time"
		} else {
			cl.Status, cl.How = report.Unknown, "timed out"
		}
	default:
		cl.Status, cl.How = report.Error, "the tools stopped with an error"
		cl.Detail = oneLine(r.LogTail)
	}
	return cl
}

// widthRe matches the message gen.WidthCheck turns into an error.
var widthRe = regexp.MustCompile(`Resizing cell port \S*\.svc_(?:dut|ref_\w+)\.(\S+) from (\d+) bits to (\d+) bits`)

func oneLine(s string) string {
	if m := widthRe.FindStringSubmatch(s); m != nil {
		return fmt.Sprintf("port %s is %s bits in the contract and %s bits in the module; a proof would be about a different design", m[1], m[2], m[3])
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if strings.Contains(strings.ToLower(l), "error") && !strings.Contains(l, "DONE") && !strings.Contains(l, "task failed") {
			return l
		}
	}
	if len(lines) > 0 {
		return strings.TrimSpace(lines[len(lines)-1])
	}
	return ""
}

func coverResults(m *report.Module, r prove.TaskResult, labels map[string]map[int]gen.Label, module string) {
	set := func(name string, st report.Status, step int, trace string) {
		if name == gen.SatisfiableClause {
			m.Satisfiable.Status, m.Satisfiable.Step = st, step
			if trace != "" {
				m.Satisfiable.Trace = filepath.ToSlash(filepath.Join(module, trace))
			}
			return
		}
		for i := range m.Covers {
			if m.Covers[i].Name == name {
				m.Covers[i].Status, m.Covers[i].Step = st, step
				if trace != "" {
					m.Covers[i].Trace = filepath.ToSlash(filepath.Join(module, trace))
				}
			}
		}
	}
	for _, h := range r.Reached {
		if lab, ok := labels[h.Loc.File][h.Loc.Line]; ok {
			set(lab.Clause, report.Reached, h.Step, h.Trace)
		}
	}
	for _, l := range r.Unreached {
		if lab, ok := labels[l.File][l.Line]; ok {
			set(lab.Clause, report.Unreached, -1, "")
		}
	}
	// Anything the log did not mention: unreached if the task ended, else error.
	fill := func(cl *report.Clause) {
		if cl.Status != report.NotRun {
			return
		}
		switch r.Status {
		case "PASS", "FAIL":
			cl.Status = report.Unreached
		case "TIMEOUT":
			cl.Status = report.Unknown
		default:
			cl.Status, cl.Detail = report.Error, oneLine(r.LogTail)
		}
	}
	for i := range m.Covers {
		fill(&m.Covers[i])
	}
	fill(&m.Satisfiable)
	if m.Satisfiable.Status == report.Unreached {
		m.Satisfiable.Detail = "the requires clauses contradict each other or the reset, so every proof of this module is empty"
	}
}

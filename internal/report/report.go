// Package report holds proof results and writes report.md and report.json.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Status of one clause.
type Status string

const (
	Proved    Status = "proved"    // holds for every input that meets the requires, at any depth
	Failed    Status = "failed"    // a counterexample exists
	Bounded   Status = "bounded"   // no failure within Depth cycles, but not proved for all
	Unknown   Status = "unknown"   // the tools gave no answer (timeout)
	Error     Status = "error"     // the tools could not run this check
	Reached   Status = "reached"   // a cover was reached
	Unreached Status = "unreached" // a cover could not be reached
	Assumed   Status = "assumed"   // a requires clause: trusted, not proved
	NotRun    Status = "not run"   // generated only
)

// Clause is the result for one clause.
type Clause struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Source string `json:"source"`
	Line   int    `json:"line"`
	Status Status `json:"status"`
	How    string `json:"how,omitempty"`    // engine, depth
	Step   int    `json:"step,omitempty"`   // counterexample or cover step
	Trace  string `json:"trace,omitempty"`  // waveform, relative to the build folder
	Detail string `json:"detail,omitempty"` // what else to know
	From   string `json:"from,omitempty"`   // the protocol use the clause came from
}

// Use is a child module replaced by its contract in this module's proof.
type Use struct {
	Module    string `json:"module"`
	Abstract  bool   `json:"abstracted"`
	AllProved bool   `json:"contract_proved"`
}

// Module is the result for one module.
type Module struct {
	Module      string   `json:"module"`
	Contract    string   `json:"contract"`
	RTL         string   `json:"rtl,omitempty"`
	WorkDir     string   `json:"work_dir"`
	Requires    []Clause `json:"requires"`
	Goals       []Clause `json:"goals"`
	Obligations []Clause `json:"obligations,omitempty"`
	Covers      []Clause `json:"covers"`
	Satisfiable Clause   `json:"requires_satisfiable"`
	Uses        []Use    `json:"uses,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// Counts are totals over the whole project. Failed, Bounded, Unknown, NotRun
// and Errors count goals and obligations together.
type Counts struct {
	Modules     int `json:"modules"`
	Goals       int `json:"goals"`
	Proved      int `json:"proved"`
	Failed      int `json:"failed"`
	Bounded     int `json:"bounded"`
	Unknown     int `json:"unknown"`
	NotRun      int `json:"not_run"`
	Errors      int `json:"errors"`
	Obligations int `json:"obligations"`
	ObligProved int `json:"obligations_proved"`
	Covers      int `json:"covers"`
	Reached     int `json:"covers_reached"`
	Assumptions int `json:"requires_trusted"`
}

// Result is the whole compile.
type Result struct {
	Depth   int      `json:"depth"`
	Engines []string `json:"engines"`
	Ran     bool     `json:"proofs_ran"`
	Modules []Module `json:"modules"`
	Counts  Counts   `json:"counts"`
}

// Tally fills in Counts.
func (r *Result) Tally() {
	c := Counts{Modules: len(r.Modules)}
	for _, m := range r.Modules {
		c.Assumptions += len(m.Requires)
		for _, g := range m.Goals {
			c.Goals++
			switch g.Status {
			case Proved:
				c.Proved++
			case Failed:
				c.Failed++
			case Bounded:
				c.Bounded++
			case Unknown:
				c.Unknown++
			case NotRun:
				c.NotRun++
			case Error:
				c.Errors++
			}
		}
		for _, o := range m.Obligations {
			c.Obligations++
			switch o.Status {
			case Proved:
				c.ObligProved++
			case Failed:
				c.Failed++
			case Bounded:
				c.Bounded++
			case Error:
				c.Errors++
			case NotRun:
				c.NotRun++
			default:
				c.Unknown++
			}
		}
		for _, cv := range append(append([]Clause{}, m.Covers...), m.Satisfiable) {
			if cv.Name == "" {
				continue
			}
			c.Covers++
			if cv.Status == Reached {
				c.Reached++
			}
		}
		if m.Error != "" {
			c.Errors++
		}
	}
	r.Counts = c
}

// Verdict is 0 when everything is proved and every cover reached, 1 when
// anything failed or could not run, and 2 when the rest is only bounded or
// unknown.
func (r *Result) Verdict() int {
	c := r.Counts
	if c.Failed > 0 || c.Errors > 0 || c.Reached < c.Covers && r.Ran {
		return 1
	}
	if c.Proved < c.Goals || c.ObligProved < c.Obligations || !r.Ran {
		return 2
	}
	return 0
}

// Write writes report.md and report.json into dir.
func (r *Result) Write(dir string) error {
	r.Tally()
	j, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), append(j, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "report.md"), []byte(r.Markdown()), 0o644)
}

var marks = map[Status]string{
	Proved: "PROVED", Failed: "FAILED", Bounded: "BOUNDED", Unknown: "UNKNOWN", Error: "ERROR",
	Reached: "REACHED", Unreached: "UNREACHED", Assumed: "ASSUMED", NotRun: "NOT RUN",
}

// Markdown is the human report.
func (r *Result) Markdown() string {
	r.Tally()
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	c := r.Counts
	p("# Niroopi contract proof report")
	p("")
	switch {
	case !r.Ran:
		p("Proofs were not run (generate only).")
	case r.Verdict() == 0:
		p("Every contract is proved: %d of %d goals, %d of %d obligations, %d of %d covers reached.", c.Proved, c.Goals, c.ObligProved, c.Obligations, c.Reached, c.Covers)
	case r.Verdict() == 1:
		p("Not proved: %d failed, %d errors, %d of %d covers reached.", c.Failed, c.Errors, c.Reached, c.Covers)
	default:
		p("Partly proved: %d of %d goals proved, %d only bounded to %d cycles, %d unknown, %d not run.", c.Proved, c.Goals, c.Bounded, r.Depth, c.Unknown, c.NotRun)
	}
	p("")
	p("| Modules | Goals | Proved | Failed | Bounded | Unknown | Obligations proved | Covers reached | Requires trusted |")
	p("|---|---|---|---|---|---|---|---|---|")
	p("| %d | %d | %d | %d | %d | %d | %d / %d | %d / %d | %d |", c.Modules, c.Goals, c.Proved, c.Failed, c.Bounded, c.Unknown, c.ObligProved, c.Obligations, c.Reached, c.Covers, c.Assumptions)
	p("")
	p("Engines: %s. Bounded depth: %d cycles.", strings.Join(r.Engines, ", "), r.Depth)
	p("")
	p("**proved** holds for every input sequence that meets the module's `requires`, from reset, with no depth limit. **bounded** means no failure within the depth, but the proof did not close. **failed** comes with a waveform. A `requires` clause is trusted, not proved: at a parent it becomes an obligation the parent must prove.")
	for _, m := range r.Modules {
		p("")
		p("## %s", m.Module)
		p("")
		p("Contract: `%s`. RTL: `%s`. Work folder: `%s`.", m.Contract, m.RTL, m.WorkDir)
		if m.Error != "" {
			p("")
			p("**Error:** %s", m.Error)
			continue
		}
		for _, u := range m.Uses {
			if u.Abstract {
				state := "fully proved"
				if !u.AllProved {
					state = "NOT fully proved, so this module's results depend on it"
				}
				p("")
				p("Uses `%s` through its contract only (assume-guarantee); that contract is %s.", u.Module, state)
			}
		}
		table := func(title string, cs []Clause) {
			if len(cs) == 0 {
				return
			}
			p("")
			p("### %s", title)
			p("")
			p("| Status | Clause | Contract | Result |")
			p("|---|---|---|---|")
			for _, cl := range cs {
				res := cl.How
				if cl.Status == Failed && cl.Step >= 0 && cl.Trace != "" {
					res = strings.TrimSpace(fmt.Sprintf("%s; counterexample at step %d, waveform `%s`", res, cl.Step, cl.Trace))
				}
				if cl.Status == Reached && cl.Step >= 0 {
					res = strings.TrimSpace(fmt.Sprintf("%s; reached at step %d", res, cl.Step))
				}
				if cl.Detail != "" {
					res = strings.TrimSpace(res + "; " + cl.Detail)
				}
				res = strings.TrimPrefix(res, "; ")
				name := fmt.Sprintf("%s `%s`", cl.Kind, cl.Name)
				if cl.From != "" {
					name += " (from " + cl.From + ")"
				}
				p("| %s | %s | `%s` | %s |", marks[cl.Status], name, strings.ReplaceAll(cl.Source, "|", "\\|"), strings.ReplaceAll(res, "|", "\\|"))
			}
		}
		table("Requires (trusted)", m.Requires)
		table("Goals", m.Goals)
		table("Obligations to child contracts", m.Obligations)
		covers := m.Covers
		if m.Satisfiable.Name != "" {
			covers = append(append([]Clause{}, covers...), m.Satisfiable)
		}
		table("Covers", covers)
	}
	return b.String()
}

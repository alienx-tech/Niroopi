// Command svcontract compiles SystemVerilog with module contracts: it lowers
// each contract to standard SystemVerilog assertions and proves it with
// SymbiYosys, module by module.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"svcontract/internal/contract"
	"svcontract/internal/gen"
	"svcontract/internal/project"
	"svcontract/internal/prove"
)

const usage = `svcontract: SystemVerilog with module contracts, proved by SymbiYosys.

Usage:
  svcontract compile [flags] [folder]   lower every contract and prove it, children first
  svcontract lower   [flags] [folder]   write the plain SystemVerilog, assertions and .sby files only
  svcontract check   [folder]           read the contracts and report problems
  svcontract prompt  <module> [folder]  print a prompt for an agent that writes the RTL
  svcontract protocols [name]           list the built-in interface contracts (AXI4-Lite, AXI4-Stream), or show one

A folder holds .sv files (plain SystemVerilog) and .svc files (SystemVerilog
plus contract blocks). The default folder is the current one.

Exit codes: 0 everything proved, 1 something failed, 2 only partly proved
(bounded or unknown), 3 input or setup problem.

Flags for compile and lower:
`

type flags struct {
	out, sby, solver string
	sbyArgs          multi
	depth, cover     int
	timeout          time.Duration
	jobs             int
	noPDR, flat      bool
	only             multi
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		newFlags(io.Discard).fs.SetOutput(stdout)
		f := newFlags(stdout)
		f.fs.PrintDefaults()
		return 0
	}
	switch args[0] {
	case "compile", "lower":
		f := newFlags(stderr)
		if err := f.fs.Parse(args[1:]); err != nil {
			return 3
		}
		dir := folder(f.fs.Args())
		p, err := project.Load(dir)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 3
		}
		o := project.Options{
			Out: f.v.out, Depth: f.v.depth, CoverDepth: f.v.cover, Solver: f.v.solver,
			PDR: !f.v.noPDR, Abstract: !f.v.flat, Run: args[0] == "compile", Only: f.v.only,
			Runner: prove.Runner{Sby: f.v.sby, Args: f.v.sbyArgs, Timeout: f.v.timeout, Jobs: f.v.jobs},
		}
		if o.Out == "" {
			o.Out = filepath.Join(dir, "svc_build")
		}
		fmt.Fprintf(stdout, "modules, children first: %s\n", strings.Join(p.Order, ", "))
		res, err := project.Compile(p, o)
		if res != nil {
			for _, m := range res.Modules {
				fmt.Fprintf(stdout, "\n%s\n", m.Module)
				if m.Error != "" {
					fmt.Fprintf(stdout, "  error: %s\n", m.Error)
				}
				for _, u := range m.Uses {
					if u.Abstract {
						fmt.Fprintf(stdout, "  uses %s through its contract\n", u.Module)
					}
				}
				for _, g := range append(append(m.Goals, m.Obligations...), append(m.Covers, m.Satisfiable)...) {
					fmt.Fprintf(stdout, "  %-9s %s %s", strings.ToUpper(string(g.Status)), g.Kind, g.Name)
					if g.How != "" {
						fmt.Fprintf(stdout, " (%s)", g.How)
					}
					if g.Trace != "" && g.Status == "failed" {
						fmt.Fprintf(stdout, " waveform %s", g.Trace)
					}
					fmt.Fprintln(stdout)
				}
			}
			res.Tally()
			c := res.Counts
			fmt.Fprintf(stdout, "\n%d/%d goals and %d/%d obligations proved; %d failed, %d bounded, %d unknown, %d not run; %d/%d covers reached\n",
				c.Proved, c.Goals, c.ObligProved, c.Obligations, c.Failed, c.Bounded, c.Unknown, c.NotRun, c.Reached, c.Covers)
			fmt.Fprintf(stdout, "report: %s\n", filepath.Join(o.Out, "report.md"))
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 3
		}
		if args[0] == "lower" {
			return 0
		}
		return res.Verdict()
	case "check":
		p, err := project.Load(folder(args[1:]))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 3
		}
		for _, n := range p.Order {
			c := p.Contracts[n]
			fmt.Fprintf(stdout, "%s (%s): %d ports, %d requires, %d goals, %d covers", n, c.File, len(c.Ports), len(c.Assumptions()), len(c.Goals()), len(c.Covers()))
			for _, u := range c.Uses {
				fmt.Fprintf(stdout, ", %s as %s on %s", u.Protocol, u.Role, u.Prefix)
			}
			if ch := p.Children[n]; len(ch) > 0 {
				fmt.Fprintf(stdout, ", uses %s", strings.Join(ch, ", "))
			}
			if p.ModFile[n] == nil {
				fmt.Fprint(stdout, ", no RTL yet")
			}
			fmt.Fprintln(stdout)
		}
		return 0
	case "protocols":
		lib := contract.Library()
		if len(args) > 1 {
			pr, ok := lib[args[1]]
			if !ok {
				fmt.Fprintf(stderr, "error: no protocol %s (built in: %s)\n", args[1], strings.Join(contract.LibraryNames(), ", "))
				return 3
			}
			fmt.Fprintf(stdout, "%s: %s\n\nsignals (prefix + name):\n", pr.Name, pr.Doc)
			for _, sg := range pr.Signals {
				opt := ""
				if sg.Optional {
					opt = ", optional"
				}
				fmt.Fprintf(stdout, "  %-8s driven by the %s%s\n", sg.Name, sg.From, opt)
			}
			fmt.Fprintln(stdout, "\nrules (the side named promises it; the other side may rely on it):")
			for _, r := range pr.Rules {
				by := "cover"
				if !r.Cover {
					by = "by " + string(r.By)
				}
				fmt.Fprintf(stdout, "  %-24s %-15s { %s }\n", r.Name, by, r.Source)
			}
			return 0
		}
		for _, n := range contract.LibraryNames() {
			fmt.Fprintf(stdout, "%-12s %s\n", n, lib[n].Doc)
		}
		fmt.Fprintln(stdout, "\nIn a contract: use <protocol> as manager|subordinate on <port prefix>;")
		return 0
	case "prompt":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "usage: svcontract prompt <module> [folder]")
			return 3
		}
		p, err := project.Load(folder(args[2:]))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 3
		}
		c, ok := p.Contracts[args[1]]
		if !ok {
			fmt.Fprintf(stderr, "error: no contract for module %s\n", args[1])
			return 3
		}
		fmt.Fprint(stdout, Prompt(c, p))
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 3
	}
}

type flagSet struct {
	fs *flag.FlagSet
	v  *flags
}

func newFlags(out io.Writer) flagSet {
	v := &flags{}
	fs := flag.NewFlagSet("svcontract", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&v.out, "o", "", "build folder (default <folder>/svc_build)")
	fs.IntVar(&v.depth, "depth", 20, "bounded depth and k for k-induction, in cycles")
	fs.IntVar(&v.cover, "cover-depth", 0, "how many cycles covers may search (default depth+10)")
	fs.StringVar(&v.sby, "sby", "sby", "SymbiYosys command")
	fs.Var(&v.sbyArgs, "sby-arg", "extra argument for SymbiYosys, repeatable (for example --sby-arg=--yosys --sby-arg=yowasp-yosys)")
	fs.StringVar(&v.solver, "solver", "z3", "SMT solver for smtbmc: z3, yices, boolector, bitwuzla")
	fs.DurationVar(&v.timeout, "timeout", 10*time.Minute, "time limit for each proof task")
	fs.IntVar(&v.jobs, "j", runtime.NumCPU(), "proof tasks run side by side")
	fs.BoolVar(&v.noPDR, "no-pdr", false, "do not retry unclosed proofs with abc pdr")
	fs.BoolVar(&v.flat, "flat", false, "prove parents with their children's real RTL instead of their contracts")
	fs.Var(&v.only, "only", "prove only this module, repeatable (all are still lowered)")
	return flagSet{fs, v}
}

func folder(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}

// Prompt is what an RTL-writing agent gets: the contract, never a test.
func Prompt(c *contract.Contract, p *project.Project) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Write the SystemVerilog RTL for module %s.\n\n", c.Module)
	fmt.Fprintf(&b, "Ports (exactly these, ANSI style, numeric ranges):\n")
	for _, port := range c.Ports {
		r := port.Range()
		if r != "" {
			r += " "
		}
		fmt.Fprintf(&b, "  %s logic %s%s\n", port.Dir, r, port.Name)
	}
	fmt.Fprintf(&b, "\nIts contract (it will be proved with SymbiYosys; `old(x)` is x one cycle earlier, A => B means B in the cycle after A):\n\n")
	if c.Clock == "" {
		fmt.Fprintf(&b, "  combinational: no clock\n")
	} else {
		fmt.Fprintf(&b, "  clock %s (rising edge)\n", c.Clock)
	}
	if c.Reset != "" {
		pol := "active high"
		if c.ResetLow {
			pol = "active low"
		}
		fmt.Fprintf(&b, "  reset %s, synchronous, %s\n", c.Reset, pol)
	}
	for _, g := range c.Ghosts {
		fmt.Fprintf(&b, "  ghost %s%s: reset %s, next %s (model state, not in the RTL)\n", g.Range(), g.Name, g.Reset, g.Next)
	}
	for _, cl := range c.Clauses {
		fmt.Fprintf(&b, "  %s %s { %s }\n", cl.Kind, cl.Name, cl.Source)
	}
	if ch := p.Children[c.Module]; len(ch) > 0 {
		fmt.Fprintf(&b, "\nIt may instantiate %s. Each is known only by its contract, and you must meet each one's requires.\n", strings.Join(ch, ", "))
	}
	fmt.Fprintf(&b, `
Rules:
- The requires clauses are all you may assume about the inputs.
- Do not use assume, restrict, anyconst or anyseq, and no initial values.
- If a proof needs facts about internal state, add helper assertions inside
  `+"`ifdef FORMAL ... `endif"+` in the RTL, about internal signals only.
- Do not change the contract.
`)
	_ = gen.TopName
	return b.String()
}

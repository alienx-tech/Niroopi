//go:build formal

// Runs the real SymbiYosys on the examples. Slow (minutes). Run with
//
//	go test -tags formal ./internal/project/
//
// NIROOPI_SBY names the sby command (default "sby"); NIROOPI_SBY_ARGS adds arguments,
// separated by spaces, for example
// "--yosys yowasp-yosys --smtbmc yowasp-yosys-smtbmc --abc yosys-abc".
package project

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"niroopi/internal/prove"
	"niroopi/internal/report"
)

func realRunner(t *testing.T) prove.Runner {
	sby := os.Getenv("NIROOPI_SBY")
	if sby == "" {
		sby = "sby"
	}
	if _, err := exec.LookPath(sby); err != nil {
		t.Skipf("%s not installed", sby)
	}
	return prove.Runner{Sby: sby, Args: strings.Fields(os.Getenv("NIROOPI_SBY_ARGS")), Timeout: 20 * time.Minute, Jobs: 4}
}

func TestFormalDemoIsProved(t *testing.T) {
	p, err := Load("../../examples/demo")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 20, PDR: true, Abstract: true, Run: true, Runner: realRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	res.Tally()
	if res.Verdict() != 0 {
		for _, m := range res.Modules {
			for _, g := range append(append(m.Goals, m.Obligations...), append(m.Covers, m.Satisfiable)...) {
				t.Logf("%s %s %s: %s %s %s", m.Module, g.Kind, g.Name, g.Status, g.How, g.Detail)
			}
		}
		t.Fatalf("demo not fully proved: %+v", res.Counts)
	}
}

func TestFormalBrokenFifoFails(t *testing.T) {
	p, err := Load("../../examples/broken")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 20, PDR: true, Abstract: true, Run: true, Runner: realRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range res.Modules[0].Goals {
		if g.Name == "full_flag" {
			if g.Status != report.Failed || g.Step < 1 || g.Trace == "" {
				t.Fatalf("full_flag: %+v", g)
			}
			return
		}
	}
	t.Fatal("no full_flag goal")
}

// solver lets NIROOPI_SOLVER pick the smtbmc solver (default z3).
func solver() string {
	if s := os.Getenv("NIROOPI_SOLVER"); s != "" {
		return s
	}
	return "z3"
}

func TestFormalAXIIsProved(t *testing.T) {
	p, err := Load("../../examples/axi")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 10, Solver: solver(), PDR: true, Abstract: true, Run: true, Runner: realRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	res.Tally()
	if res.Verdict() != 0 {
		for _, m := range res.Modules {
			for _, g := range append(append(m.Goals, m.Obligations...), append(m.Covers, m.Satisfiable)...) {
				t.Logf("%s %s %s: %s %s %s", m.Module, g.Kind, g.Name, g.Status, g.How, g.Detail)
			}
		}
		t.Fatalf("axi examples not fully proved: %+v", res.Counts)
	}
}

func TestFormalBrokenAXIIsCaught(t *testing.T) {
	p, err := Load("../../examples/axi_broken")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 10, Solver: solver(), PDR: true, Abstract: true, Run: true, Runner: realRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"axil_regs":   "s_axil_b_only_after_write",
		"axi_ram":     "s_axi_rlast_on_last_beat",
		"axil_to_apb": "m_apb_access_held_until_ready",
	}
	for _, m := range res.Modules {
		found := false
		for _, g := range m.Goals {
			if g.Name == want[m.Module] {
				found = true
				if g.Status != report.Failed || g.Step < 1 || g.From == "" {
					t.Errorf("%s %s: %+v", m.Module, g.Name, g)
				}
			}
		}
		if !found {
			t.Errorf("%s: no goal %s", m.Module, want[m.Module])
		}
	}
}

// A parent that breaks a child's requires must be caught whatever the child
// promises, and one that keeps them must still be proved.
func TestFormalObligations(t *testing.T) {
	r := realRunner(t)
	for _, tc := range []struct {
		name, child, parent, requires string
		want                          report.Status
	}{
		{"aliased promise", `module child (input logic clk, input logic rst, input logic a, input logic b, output logic y);
  always_ff @(posedge clk) if (rst) y <= 1'b0; else y <= a && b;
endmodule
contract child {
  clock clk;
  reset rst;
  requires never_both { !(a && b) }
  ensures  stays_exclusive { !(a && b) }
  ensures  y_low { reset => !y }
}
`, `module parent (input logic clk, input logic rst, input logic a, input logic b, output logic y);
  child u (.clk(clk), .rst(rst), .a(a), .b(b), .y(y));
endmodule
contract parent {
  clock clk;
  reset rst;
  ensures y_low { reset => !y }
}
`, "never_both", report.Failed},
		{"promise about an output that follows the input", `module child (input logic clk, input logic rst, input logic a, output logic x);
  assign x = a;
endmodule
contract child { clock clk; reset rst;
  requires r { !(a && x) }
  ensures  x_low { !x }
}
`, `module parent (input logic clk, input logic rst, input logic i, output logic y);
  child u (.clk(clk), .rst(rst), .a(i), .x(y));
endmodule
contract parent { clock clk; reset rst; ensures t { y == y } }
`, "r", report.Failed},
		{"ghost out of range after the break", `module child (input logic clk, input logic rst, input logic inc, output logic full);
  logic [2:0] c;
  assign full = (c == 3'd3);
  always_ff @(posedge clk) if (rst) c <= 3'd0; else if (inc && c != 3'd3) c <= c + 3'd1;
endmodule
contract child { clock clk; reset rst;
  ghost [2:0] n { reset 0; next n + inc; }
  requires r { full -> !inc }
  ensures  bound { n <= 3 }
  ensures  flag { full == (n == 3) }
}
`, `module parent (input logic clk, input logic rst, input logic i, output logic y);
  child u (.clk(clk), .rst(rst), .inc(i), .full(y));
endmodule
contract parent { clock clk; reset rst; ensures t { reset => !y } }
`, "r", report.Failed},
		{"parent that needs the promise in the same cycle", `module child (input logic clk, input logic rst, input logic [3:0] idx, output logic [3:0] n);
  always_ff @(posedge clk) if (rst) n <= 4'd0; else n <= (n == 4'd3) ? 4'd0 : n + 4'd1;
endmodule
contract child { clock clk; reset rst;
  requires small { idx <= 3 }
  ensures  n_small { n <= 3 }
}
`, `module parent (input logic clk, input logic rst, output logic [3:0] y);
  child u (.clk(clk), .rst(rst), .idx(y), .n(y));
endmodule
contract parent { clock clk; reset rst; ensures t { y <= 3 } }
`, "small", report.Proved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "child.svc", tc.child)
			write(t, dir, "parent.svc", tc.parent)
			p, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Compile(p, Options{Out: t.TempDir(), Depth: 6, PDR: true, Abstract: true, Run: true, Runner: r})
			if err != nil {
				t.Fatal(err)
			}
			obs := res.Modules[1].Obligations
			if len(obs) != 1 || obs[0].Name != "child."+tc.requires || obs[0].Status != tc.want {
				t.Fatalf("obligations %+v, want %s", obs, tc.want)
			}
		})
	}
}

// The contract gives a 4-bit port, the parameterized module has 8 bits.
func TestFormalWrongWidthIsRefused(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "r.svc", `module r #(parameter int W = 8) (input logic clk, input logic rst, input logic [W-1:0] d, output logic [W-1:0] q);
  always_ff @(posedge clk) if (rst) q <= '0; else q <= d;
endmodule
contract r {
  clock clk;
  reset rst;
  input clk, rst;
  input [3:0] d;
  output [7:0] q;
  ensures small { q <= 15 }
}
`)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 5, PDR: true, Abstract: true, Run: true, Runner: realRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	if g := res.Modules[0].Goals[0]; g.Status != report.Error || !strings.Contains(g.Detail, "port d is 4 bits") {
		t.Fatalf("goal %+v", g)
	}
}

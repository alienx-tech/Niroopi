package gen

import (
	"strings"
	"testing"

	"niroopi/internal/contract"
)

const fifoSrc = `module fifo (
  input  logic       clk,
  input  logic       rst,
  input  logic       wr_en,
  input  logic       rd_en,
  output logic       full,
  output logic       empty
);
endmodule
contract fifo {
  clock clk;
  reset rst;
  requires no_write_when_full { full -> !wr_en }
  ensures not_both { !(full && empty) }
  ensures reset_empties { reset => empty }
  cover fills_up { full }
}
`

func mustContract(t *testing.T, src, module string) *contract.Contract {
	t.Helper()
	sv, cs, _, err := contract.ParseFile("t.svc", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Module != module {
			continue
		}
		ports, _, err := contract.HeaderPorts(sv, module)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Bind(ports); err != nil {
			t.Fatal(err)
		}
		return c
	}
	t.Fatalf("no contract for %s", module)
	return nil
}

func lineOf(src, needle string) int {
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	return -1
}

func TestCheckerAssumesRequiresAndGuardsEachGoal(t *testing.T) {
	c := mustContract(t, fifoSrc, "fifo")
	l := Checker(c, 20)
	for _, want := range []string{
		"module fifo_svc_check (",
		"assume(svc_rst)",             // every proof starts in reset
		"assume(!(full) || (!wr_en))", // the requires
		"`ifdef SVC_GOAL_0",
		"`ifdef SVC_GOAL_1",
		"`ifdef SVC_COVER",
		"cover(svc_steps == 8'd8)", // requires are satisfiable
	} {
		if !strings.Contains(l.Src, want) {
			t.Errorf("checker lacks %q:\n%s", want, l.Src)
		}
	}
	if strings.Contains(l.Src, "SVC_OBLIGE") {
		t.Error("a checker must not assert its own requires")
	}
	// The label map points the assert line at the right clause.
	n := lineOf(l.Src, "assert(!(full && empty))")
	if n < 0 {
		t.Fatalf("goal assert missing:\n%s", l.Src)
	}
	if lab := l.Lines[n]; lab.Role != "goal" || lab.Clause != "not_both" {
		t.Errorf("line %d labelled %+v, want goal not_both", n, lab)
	}
}

func TestStubAssumesEnsuresAndAssertsRequires(t *testing.T) {
	c := mustContract(t, fifoSrc, "fifo")
	l := StubModule(c, 20, nil)
	for _, want := range []string{
		"module fifo (",
		"(* anyseq *) wire svc_free_full;",
		"assign full = svc_free_full;",
		"assume(!(full && empty))",
		"`ifdef SVC_OBLIGE_fifo_0",
		"assert(!(full) || (!wr_en))",
	} {
		if !strings.Contains(l.Src, want) {
			t.Errorf("stub lacks %q:\n%s", want, l.Src)
		}
	}
	if strings.Contains(l.Src, "assume(svc_rst)") {
		t.Error("a stub must not force the parent's reset")
	}
	n := lineOf(l.Src, "assert(!(full) || (!wr_en))")
	if lab := l.Lines[n]; lab.Role != "obligation" || lab.Clause != "no_write_when_full" {
		t.Errorf("obligation line labelled %+v", lab)
	}
}

func TestTopConnectsDesignAndChecker(t *testing.T) {
	c := mustContract(t, fifoSrc, "fifo")
	l := Top(c)
	if !strings.Contains(l.Src, "fifo svc_dut (") || !strings.Contains(l.Src, "fifo_svc_check svc_chk (") {
		t.Fatalf("top does not instantiate both:\n%s", l.Src)
	}
	if !strings.Contains(l.Src, "wire full;") || strings.Contains(l.Src, "input full") {
		t.Errorf("outputs must be wires, not inputs:\n%s", l.Src)
	}
}

func TestEquivUsesReference(t *testing.T) {
	src := `module mul (input logic [3:0] a, input logic [3:0] b, output logic [7:0] p); endmodule
contract mul {
  clock none; reset none;
  reference mul_ref in "mul_ref.sv";
  ensures same { equiv mul_ref }
}
`
	c := mustContract(t, src, "mul")
	l := Checker(c, 20)
	for _, want := range []string{"mul_ref svc_ref_mul_ref", "$global_clock", "svc_ref_mul_ref_p"} {
		if !strings.Contains(l.Src, want) {
			t.Errorf("checker lacks %q:\n%s", want, l.Src)
		}
	}
}

func TestSbyOnlyListsUsedModes(t *testing.T) {
	tasks := []Task{{Name: "g0", Mode: "prove", Define: GoalDefine(0)}}
	s := Sby("fifo_svc_top", tasks, []string{"fifo.sv", "a.sv"}, SbyOptions{Depth: 12, Timeout: 60, Engine: "abc pdr"})
	if strings.Contains(s, "cover:") {
		t.Errorf("sby refuses a cover: line with no cover task:\n%s", s)
	}
	for _, want := range []string{"g0 prove", "prove: depth 12", "prove: abc pdr", "g0: verilog_defines -DSVC_GOAL_0", "read -formal a.sv\nread -formal fifo.sv", "prep -top fifo_svc_top", "timeout 60"} {
		if !strings.Contains(s, want) {
			t.Errorf("sby lacks %q:\n%s", want, s)
		}
	}
	tasks = append(tasks, Task{Name: "covers", Mode: "cover", Define: CoverDefine})
	s = Sby("t", tasks, nil, SbyOptions{Depth: 10, CoverDepth: 15, Engine: "smtbmc z3"})
	for _, want := range []string{"cover: mode cover", "cover: depth 15", "smtbmc z3"} {
		if !strings.Contains(s, want) {
			t.Errorf("sby lacks %q:\n%s", want, s)
		}
	}
}

func TestSatisfiableSteps(t *testing.T) {
	for depth, want := range map[int]int{1: 2, 4: 2, 10: 5, 20: 8, 100: 8} {
		if got := SatisfiableSteps(depth); got != want {
			t.Errorf("SatisfiableSteps(%d) = %d, want %d", depth, got, want)
		}
	}
}

// In the cycle that breaks a requires, a stub may rely only on promises proved
// for that cycle; any other could hide the break.
func TestStubDoesNotHideABrokenRequires(t *testing.T) {
	c := mustContract(t, fifoSrc, "fifo")
	l := StubModule(c, 20, map[string]bool{"reset_empties": true})
	for _, want := range []string{
		"if (svc_req_ok && svc_past_valid && !svc_rst) assume(!(full && empty));",
		"if (svc_req_held && svc_past_valid && $past(svc_rst) && !svc_rst) assume(empty);",
	} {
		if !strings.Contains(l.Src, want) {
			t.Errorf("stub lacks %q:\n%s", want, l.Src)
		}
	}
}

func TestSbyRefusesResizedPortsAndTakesMoreDefines(t *testing.T) {
	s := Sby("t", []Task{{Name: "o", Mode: "prove", Define: "A", Also: []string{"B"}}}, nil, SbyOptions{Depth: 5, Engine: "smtbmc"})
	for _, want := range []string{"o: verilog_defines -DA -DB\n", "logger -werror \"" + WidthCheck + "\"\nprep -top t"} {
		if !strings.Contains(s, want) {
			t.Errorf("sby lacks %q:\n%s", want, s)
		}
	}
}

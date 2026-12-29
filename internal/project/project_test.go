package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"niroopi/internal/prove"
	"niroopi/internal/report"
)

const demo = "../../examples/demo"

func TestLoadOrdersChildrenFirst(t *testing.T) {
	p, err := Load(demo)
	if err != nil {
		t.Fatal(err)
	}
	pos := map[string]int{}
	for i, m := range p.Order {
		pos[m] = i
	}
	if len(p.Order) != 3 {
		t.Fatalf("order %v", p.Order)
	}
	if pos["fifo"] > pos["stream_buffer"] {
		t.Errorf("fifo must be proved before stream_buffer: %v", p.Order)
	}
	if got := p.Children["stream_buffer"]; len(got) != 1 || got[0] != "fifo" {
		t.Errorf("children of stream_buffer = %v", got)
	}
	if _, ok := p.Contracts["mul8_ref"]; ok {
		t.Error("a reference model has no contract")
	}
}

func write(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRefusesAssumeInRTL(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.svc", `module m(input logic clk, input logic a, output logic y);
  assign y = a;
  always @(posedge clk) assume(a);
endmodule
contract m { clock clk; reset none; ensures e { y == a } }
`)
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "not allowed") || !strings.Contains(err.Error(), "m.svc:3") {
		t.Fatalf("want a refusal at m.svc:3, got %v", err)
	}
}

func TestLoadAllowsAssertUnderFormal(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.svc", "module m(input logic clk, input logic a, output logic y);\n  assign y = a;\n`ifdef FORMAL\n  always @(posedge clk) assert(y == a);\n`endif\nendmodule\ncontract m { clock clk; reset none; ensures e { y == a } }\n")
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
}

func TestLoadNeedsAContract(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.sv", "module m(input logic a, output logic y); assign y = a; endmodule\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "no contracts") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadChecksReferencePorts(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.svc", `module m(input logic [3:0] a, output logic [3:0] y); assign y = a; endmodule
contract m { clock none; reset none; reference r in "r.sv"; ensures e { equiv r } }
`)
	write(t, dir, "r.sv", "module r(input logic [3:0] a, output logic [4:0] y); assign y = a; endmodule\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "exactly the ports") {
		t.Fatalf("got %v", err)
	}
}

func TestGenerateOnly(t *testing.T) {
	p, err := Load(demo)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	res, err := Compile(p, Options{Out: out, Depth: 10, PDR: true, Abstract: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		"fifo/fifo.sv", "fifo/fifo_svc_check.sv", "fifo/fifo_svc_top.sv", "fifo/fifo.sby", "fifo/fifo_pdr.sby",
		"stream_buffer/fifo_svc_stub.sv", "stream_buffer/stream_buffer.sby",
		"mul8/mul8_ref.sv", "report.md", "report.json",
	} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	// With the child abstracted, the parent's proof must not read the real fifo.
	sby, _ := os.ReadFile(filepath.Join(out, "stream_buffer", "stream_buffer.sby"))
	if strings.Contains(string(sby), "read -formal fifo.sv") {
		t.Errorf("parent proof reads the real child:\n%s", sby)
	}
	if !strings.Contains(string(sby), "fifo_svc_stub.sv") || !strings.Contains(string(sby), "o_fifo_0") {
		t.Errorf("parent proof lacks the stub or its obligations:\n%s", sby)
	}
	// The lowered RTL is plain SystemVerilog: no contract block left.
	rtl, _ := os.ReadFile(filepath.Join(out, "fifo", "fifo.sv"))
	if strings.Contains(string(rtl), "ensures") {
		t.Error("contract text left in the lowered RTL")
	}
	res.Tally()
	if res.Ran || res.Counts.NotRun == 0 || res.Verdict() != 2 {
		t.Errorf("generate only: ran=%v counts %+v", res.Ran, res.Counts)
	}
}

// fakeSby stands in for SymbiYosys. It writes a log for each task: every goal
// passes except the one named in FAKE_FAIL, which fails on the assert line
// after its `ifdef; every cover in the checker is reached.
const fakeSby = `#!/bin/sh
while [ "$1" = "-j" ] || [ "$1" = "--yosys" ]; do shift 2; done
[ "$1" = "-f" ] && shift
file="$1"; shift
base="${file%.sby}"
check=$(ls *_svc_check.sv 2>/dev/null | head -n 1)
for task in "$@"; do
  d="${base}_${task}"; mkdir -p "$d"
  case "$task" in
  covers)
    grep -n 'cover(' "$check" | cut -d: -f1 | while read -r n; do
      echo "SBY [x] summary: cover trace: $d/engine_0/trace.vcd"
      echo "SBY [x] summary:   reached cover statement top.\$cover at $check:$n.1-$n.9 in step 2"
    done > "$d/logfile.txt"
    echo "SBY [x] DONE (PASS, rc=0)" >> "$d/logfile.txt" ;;
  *)
    if [ "$task" = "$FAKE_FAIL" ]; then
      i=${task#g}
      n=$(grep -n "ifdef SVC_GOAL_$i\$" "$check" | cut -d: -f1); n=$((n+1))
      {
        echo "SBY [x] summary: engine_0 (smtbmc z3) returned FAIL for basecase"
        echo "SBY [x] summary: counterexample trace [basecase]: $d/engine_0/trace.vcd"
        echo "SBY [x] summary:   failed assertion top.\$assert at $check:$n.5-$n.20 in step 7"
        echo "SBY [x] DONE (FAIL, rc=2)"
      } > "$d/logfile.txt"
    else
      {
        echo "SBY [x] summary: engine_0 (smtbmc z3) returned pass for basecase"
        echo "SBY [x] summary: successful proof by k-induction."
        echo "SBY [x] DONE (PASS, rc=0)"
      } > "$d/logfile.txt"
    fi ;;
  esac
done
`

func fakeRunner(t *testing.T) prove.Runner {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	bin := filepath.Join(t.TempDir(), "sby")
	if err := os.WriteFile(bin, []byte(fakeSby), 0o755); err != nil {
		t.Fatal(err)
	}
	return prove.Runner{Sby: bin}
}

func TestCompileMapsResults(t *testing.T) {
	p, err := Load(demo)
	if err != nil {
		t.Fatal(err)
	}
	r := fakeRunner(t)
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 10, Abstract: true, Run: true, Runner: r})
	if err != nil {
		t.Fatal(err)
	}
	res.Tally()
	c := res.Counts
	if c.Proved != c.Goals || c.ObligProved != c.Obligations || c.Reached != c.Covers || res.Verdict() != 0 {
		t.Fatalf("all should pass with the fake: %+v", c)
	}
	for _, m := range res.Modules {
		if m.Satisfiable.Status != report.Reached {
			t.Errorf("%s: requires_are_satisfiable %s", m.Module, m.Satisfiable.Status)
		}
		if m.Module == "stream_buffer" && (len(m.Uses) != 1 || !m.Uses[0].Abstract || !m.Uses[0].AllProved) {
			t.Errorf("stream_buffer uses %+v", m.Uses)
		}
	}
}

func TestCompileReportsFailureWithStep(t *testing.T) {
	p, err := Load(demo)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_FAIL", "g1")
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 10, Abstract: true, Run: true, Only: []string{"fifo"}, Runner: fakeRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	g := res.Modules[0].Goals[1]
	if g.Status != report.Failed || g.Step != 7 || g.Detail != "" || !strings.HasSuffix(g.Trace, "trace.vcd") {
		t.Fatalf("goal %+v", g)
	}
	if res.Modules[0].Goals[0].Status != report.Proved {
		t.Errorf("other goals must still pass: %+v", res.Modules[0].Goals[0])
	}
	res.Tally()
	if res.Verdict() != 1 {
		t.Errorf("verdict %d", res.Verdict())
	}
}

func TestAXIExamplesGenerate(t *testing.T) {
	p, err := Load("../../examples/axi")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Order) != 5 {
		t.Fatalf("modules %v", p.Order)
	}
	out := t.TempDir()
	res, err := Compile(p, Options{Out: out, Depth: 10, PDR: true, Abstract: true})
	if err != nil {
		t.Fatal(err)
	}
	chk, _ := os.ReadFile(filepath.Join(out, "axil_to_apb", "axil_to_apb_svc_check.sv"))
	for _, want := range []string{"m_apb_access_held_until_ready", "s_axil_b_only_after_write", "s_axil_aw_open"} {
		if !strings.Contains(string(chk), want) {
			t.Errorf("checker lacks %s", want)
		}
	}
	for _, m := range res.Modules {
		if m.Module != "axil_to_apb" {
			continue
		}
		for _, g := range m.Goals {
			if g.Name == "m_apb_access_held_until_ready" && g.From != "apb as manager on m_apb_" {
				t.Errorf("from %q", g.From)
			}
		}
	}
}

// With ten or more goals, task g12 sorts before g2; its result must still
// land on the twelfth goal (regression: results were matched by position).
func TestCompileMapsTenOrMoreGoals(t *testing.T) {
	p, err := Load("../../examples/axi")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_FAIL", "g12")
	res, err := Compile(p, Options{Out: t.TempDir(), Depth: 10, Abstract: true, Run: true, Only: []string{"axi_ram"}, Runner: fakeRunner(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Modules {
		if m.Module != "axi_ram" {
			continue
		}
		if len(m.Goals) < 13 {
			t.Fatalf("goals %d", len(m.Goals))
		}
		for i, g := range m.Goals {
			want := report.Proved
			if i == 12 {
				want = report.Failed
			}
			if g.Status != want {
				t.Errorf("goal %d %s: %s, want %s", i, g.Name, g.Status, want)
			}
		}
		if m.Goals[12].Name != "s_axi_rlast_on_last_beat" {
			t.Errorf("goal 12 is %s", m.Goals[12].Name)
		}
	}
}

// A header with a parameterized range still gives names and directions, and
// the contract's own port list must agree with them.
func TestLoadChecksPortsOfParameterizedHeader(t *testing.T) {
	rtl := "module m #(parameter W = 8) (input logic clk, input logic [W-1:0] d, output logic [W-1:0] q); assign q = d; endmodule\n"
	for ports, want := range map[string]string{
		"input clk; input [7:0] d; output [7:0] q;":                "",
		"input clk; input [7:0] d, q; output [7:0] z;":             "port z",
		"input clk; input [7:0] d; input [7:0] x; output [7:0] q;": "has 4 ports",
		"": "not two numbers",
	} {
		dir := t.TempDir()
		write(t, dir, "m.svc", rtl+"contract m { clock clk; reset none; "+ports+" ensures e { q == q } }\n")
		_, err := Load(dir)
		if want == "" && err != nil {
			t.Errorf("%q: %v", ports, err)
		}
		if want != "" && err == nil {
			t.Errorf("%q: want an error", ports)
		}
	}
}

func TestWidthMismatchIsExplained(t *testing.T) {
	got := oneLine("SBY [r_g0] base: ERROR: Resizing cell port r_svc_top.svc_dut.d from 4 bits to 8 bits.\nSBY [r_g0] base: task failed. ERROR.\nSBY [r_g0] DONE (ERROR, rc=16)")
	if !strings.Contains(got, "port d is 4 bits in the contract and 8 bits in the module") {
		t.Errorf("got %q", got)
	}
}

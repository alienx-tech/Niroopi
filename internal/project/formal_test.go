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

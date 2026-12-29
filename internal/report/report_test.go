package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func result(goal, oblig, cover Status) *Result {
	return &Result{
		Depth: 20, Ran: true, Engines: []string{"smtbmc z3"},
		Modules: []Module{{
			Module:      "fifo",
			Requires:    []Clause{{Kind: "requires", Name: "no_write_when_full", Status: Assumed}},
			Goals:       []Clause{{Kind: "ensures", Name: "a", Status: Proved}, {Kind: "ensures", Name: "b", Status: goal, Step: 17, Trace: "fifo/fifo_g1/engine_0/trace.vcd"}},
			Obligations: []Clause{{Kind: "requires", Name: "child.x", Status: oblig}},
			Covers:      []Clause{{Kind: "cover", Name: "fills_up", Status: cover}},
			Satisfiable: Clause{Kind: "cover", Name: "requires_are_satisfiable", Status: Reached},
		}},
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		goal, oblig, cover Status
		want               int
	}{
		{Proved, Proved, Reached, 0},
		{Failed, Proved, Reached, 1},
		{Proved, Failed, Reached, 1},
		{Proved, Proved, Unreached, 1},
		{Error, Proved, Reached, 1},
		{Bounded, Proved, Reached, 2},
		{Unknown, Proved, Reached, 2},
		{Proved, Bounded, Reached, 2},
	}
	for _, c := range cases {
		r := result(c.goal, c.oblig, c.cover)
		r.Tally()
		if got := r.Verdict(); got != c.want {
			t.Errorf("goal %s oblig %s cover %s: verdict %d, want %d", c.goal, c.oblig, c.cover, got, c.want)
		}
	}
}

func TestNotRunIsNotProved(t *testing.T) {
	r := result(NotRun, NotRun, NotRun)
	r.Ran = false
	r.Tally()
	if r.Counts.NotRun != 2 || r.Counts.Unknown != 0 {
		t.Errorf("counts %+v", r.Counts)
	}
	if r.Verdict() != 2 {
		t.Errorf("verdict %d", r.Verdict())
	}
}

func TestTally(t *testing.T) {
	r := result(Failed, Proved, Reached)
	r.Tally()
	c := r.Counts
	if c.Goals != 2 || c.Proved != 1 || c.Failed != 1 || c.Obligations != 1 || c.ObligProved != 1 || c.Covers != 2 || c.Reached != 2 || c.Assumptions != 1 {
		t.Errorf("counts %+v", c)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	r := result(Failed, Proved, Reached)
	if err := r.Write(dir); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Not proved", "FAILED", "no_write_when_full", "trace.vcd", "fifo"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("report.md lacks %q:\n%s", want, md)
		}
	}
	j, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var back Result
	if err := json.Unmarshal(j, &back); err != nil {
		t.Fatal(err)
	}
	if back.Counts.Failed != 1 || back.Modules[0].Goals[1].Step != 17 {
		t.Errorf("json round trip lost data: %+v", back.Counts)
	}
}

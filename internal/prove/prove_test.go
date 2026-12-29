package prove

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The logs in testdata come from real SymbiYosys runs (yowasp 0.33) on the
// examples.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPassByInduction(t *testing.T) {
	r := Parse("g0", fixture(t, "pass_induction.log"))
	if r.Status != "PASS" || !r.Induction || !r.BasecasePassed {
		t.Fatalf("got %+v", r)
	}
	if len(r.Failed) != 0 || r.Step != -1 {
		t.Errorf("a pass has no failure: %+v", r)
	}
}

func TestUnknownWhenInductionDoesNotClose(t *testing.T) {
	r := Parse("g0", fixture(t, "unknown_induction.log"))
	if r.Status != "UNKNOWN" || !r.BasecasePassed || r.Induction {
		t.Fatalf("got %+v", r)
	}
	if len(r.Failed) != 0 || r.Trace != "" {
		t.Errorf("an induction-only failure is not a bug: failed %v trace %q", r.Failed, r.Trace)
	}
}

func TestPdrPass(t *testing.T) {
	r := Parse("g0", fixture(t, "pdr_pass.log"))
	if r.Status != "PASS" || r.EngineFail {
		t.Fatalf("got %+v", r)
	}
}

func TestFailGivesStepAndTrace(t *testing.T) {
	r := Parse("g1", fixture(t, "fail_basecase.log"))
	if r.Status != "FAIL" {
		t.Fatalf("status %s", r.Status)
	}
	if r.Step != 17 {
		t.Errorf("step %d, want 17 (the basecase step, not the induction one)", r.Step)
	}
	if r.Trace != "fifo_g1/engine_0/trace.vcd" {
		t.Errorf("trace %q", r.Trace)
	}
	if len(r.Failed) != 1 || r.Failed[0] != (Loc{"fifo_svc_check.sv", 34}) {
		t.Errorf("failed %v", r.Failed)
	}
}

func TestCoversUseEndLineOfRange(t *testing.T) {
	r := Parse("covers", fixture(t, "covers.log"))
	if r.Status != "PASS" {
		t.Fatalf("status %s", r.Status)
	}
	want := map[int]int{61: 1, 58: 3, 54: 18} // line -> step
	if len(r.Reached) != len(want) {
		t.Fatalf("reached %v", r.Reached)
	}
	for _, h := range r.Reached {
		step, ok := want[h.Loc.Line]
		if !ok || step != h.Step {
			t.Errorf("cover at line %d step %d not expected", h.Loc.Line, h.Step)
		}
		if h.Trace == "" {
			t.Errorf("cover at line %d has no trace", h.Loc.Line)
		}
	}
	for _, h := range r.Reached {
		if h.Loc.Line == 61 && h.Trace != "fifo_covers/engine_0/trace0.vcd" {
			t.Errorf("line 61 trace %q", h.Trace)
		}
	}
}

func TestUnreachedCover(t *testing.T) {
	log := `SBY  1:00:00 [t_covers] summary: engine_0 (smtbmc) returned FAIL
SBY  1:00:00 [t_covers] summary: cover trace: t_covers/engine_0/trace0.vcd
SBY  1:00:00 [t_covers] summary:   reached cover statement top.chk.$cover$chk.sv:40$1 at chk.sv:40.5-40.20 in step 3
SBY  1:00:00 [t_covers] summary:   unreached cover statement top.chk.$cover$chk.sv:44$2 at chk.sv:42.21-44.30
SBY  1:00:00 [t_covers] DONE (FAIL, rc=2)
`
	r := Parse("covers", log)
	if len(r.Reached) != 1 || r.Reached[0].Loc.Line != 40 {
		t.Errorf("reached %v", r.Reached)
	}
	if len(r.Unreached) != 1 || r.Unreached[0].Line != 44 {
		t.Errorf("unreached %v", r.Unreached)
	}
}

func TestNoDoneLineIsError(t *testing.T) {
	r := Parse("g0", "ERROR: Invalid task specifier \"cover:\".\n")
	if r.Status != "ERROR" {
		t.Fatalf("status %s", r.Status)
	}
}

func TestRunnerReportsMissingTool(t *testing.T) {
	_, _, err := Runner{Sby: "no-such-sby-here"}.Run(t.TempDir(), "x.sby", []string{"g0"})
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestWholeRunLimit(t *testing.T) {
	r := Runner{Timeout: time.Minute, Jobs: 4}
	if got := r.wholeRunLimit(13); got != 5*time.Minute {
		t.Errorf("13 tasks, 4 at a time: got %v", got)
	}
	if got := (Runner{Timeout: time.Minute}).wholeRunLimit(2); got != 3*time.Minute {
		t.Errorf("2 tasks one at a time: got %v", got)
	}
}

func TestMoreThanFiveCovers(t *testing.T) {
	log, err := os.ReadFile("testdata/more_covers/logfile.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := Parse("covers", string(log)); len(got.Reached) != 5 {
		t.Fatalf("logfile alone lists 5 covers, got %d", len(got.Reached))
	}
	full := withFullSummary(string(log), "testdata/more_covers", "axil_to_apb_covers")
	r := Parse("covers", full)
	if len(r.Reached) != 6 {
		t.Fatalf("want 6 reached covers, got %d: %+v", len(r.Reached), r.Reached)
	}
	last := r.Reached[len(r.Reached)-1]
	if last.Loc.Line != 98 || last.Trace != "axil_to_apb_covers/engine_0/trace5.vcd" || last.Step != 6 {
		t.Errorf("sixth cover %+v", last)
	}
}

func TestExecRunsSymbiYosysTheCallersWay(t *testing.T) {
	dir := t.TempDir()
	var got []string
	r := Runner{Sby: "sby", Args: []string{"--yosys", "y"}, Jobs: 2, Exec: func(_ context.Context, d string, argv []string) (string, error) {
		got = argv
		os.MkdirAll(filepath.Join(d, "x_g0"), 0o755)
		return "ran\n", os.WriteFile(filepath.Join(d, "x_g0", "logfile.txt"), []byte("SBY 1:00:00 [x_g0] DONE (PASS, rc=0)\n"), 0o644)
	}}
	res, out, err := r.Run(dir, "x.sby", []string{"g0"})
	if err != nil || out != "ran\n" || res["g0"].Status != "PASS" {
		t.Fatalf("%+v %q %v", res, out, err)
	}
	if strings.Join(got, " ") != "sby --yosys y -j 2 -f x.sby g0" {
		t.Errorf("argv %q", got)
	}
	r.Exec = func(context.Context, string, []string) (string, error) { return "", errors.New("no container") }
	if _, _, err := r.Run(dir, "x.sby", []string{"g0"}); !errors.Is(err, ErrSetup) {
		t.Errorf("an Exec error is a setup error: %v", err)
	}
}

// A location can come without a source range (regression: this recursed until
// the stack ran out).
func TestLocationWithoutARange(t *testing.T) {
	r := Parse("g0", "SBY [x] summary:   failed assertion top.$assert at foo.sv:12 in step 3\nSBY [x] DONE (FAIL, rc=2)\n")
	if len(r.Failed) != 1 || r.Failed[0] != (Loc{"foo.sv", 12}) || r.Step != 3 {
		t.Fatalf("got %+v", r)
	}
}

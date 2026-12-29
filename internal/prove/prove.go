// Package prove runs SymbiYosys and reads its results.
package prove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Loc is a source location from a SymbiYosys log.
type Loc struct {
	File string
	Line int
}

// CoverHit is a reached cover statement.
type CoverHit struct {
	Loc   Loc
	Step  int
	Trace string
}

// TaskResult is what one SymbiYosys task found.
type TaskResult struct {
	Task           string
	Status         string // PASS, FAIL, UNKNOWN, TIMEOUT, ERROR
	BasecasePassed bool   // bounded model check found no failure
	Induction      bool   // k-induction closed the proof
	EngineFail     bool   // an engine reported FAIL even if sby ended in ERROR
	Step           int    // counterexample step, -1 if none
	Trace          string // counterexample trace (.vcd), relative to the sby folder
	Failed         []Loc  // failed assertions
	Reached        []CoverHit
	Unreached      []Loc
	LogTail        string
}

var (
	doneRe      = regexp.MustCompile(`DONE \((PASS|FAIL|UNKNOWN|TIMEOUT|ERROR)`)
	locRe       = regexp.MustCompile(`\bat ([A-Za-z0-9_./-]+\.s?v):(\d+)(?:\.\d+-(\d+)\.\d+)?`)
	stepRe      = regexp.MustCompile(`\bstep (\d+)`)
	traceRe     = regexp.MustCompile(`summary: counterexample trace(?: \[basecase\])?: (\S+)`)
	coverTrace  = regexp.MustCompile(`summary: cover trace: (\S+)`)
	reachedRe   = regexp.MustCompile(`[Rr]eached cover statement`)
	unreachedRe = regexp.MustCompile(`summary:\s+(?:unreached cover statement\b.*|\S+\$cover\S* at .*)`)
)

// locLine returns the line of a matched location. Yosys gives a statement's
// source range as L1.C1-L2.C2, and the range of a statement that follows an
// `ifdef can start on an earlier line, so the end line is the reliable one.
func locLine(m []string) int {
	if len(m) > 3 && m[3] != "" {
		n, _ := strconv.Atoi(m[3])
		return n
	}
	n, _ := strconv.Atoi(m[2])
	return n
}

// Parse reads a task's logfile.txt.
func Parse(task, log string) TaskResult {
	r := TaskResult{Task: task, Step: -1}
	if m := doneRe.FindAllStringSubmatch(log, -1); len(m) > 0 {
		r.Status = m[len(m)-1][1]
	} else {
		r.Status = "ERROR"
	}
	inUnreached, inInduction := false, false
	for _, line := range strings.Split(log, "\n") {
		switch {
		case strings.Contains(line, "returned pass for basecase"), strings.Contains(line, "returned PASS for basecase"):
			r.BasecasePassed = true
		case strings.Contains(line, "successful proof by k-induction"):
			r.Induction = true
		case strings.Contains(line, "summary: engine_") && strings.Contains(line, "returned FAIL") && !strings.Contains(line, "for induction"):
			r.EngineFail = true
		}
		if strings.Contains(line, "summary: counterexample trace") {
			// The assertions listed after an induction trace failed only in the
			// induction step, from an unreachable state; they are not bugs.
			inInduction = strings.Contains(line, "[induction]")
		}
		if m := traceRe.FindStringSubmatch(line); m != nil && !strings.Contains(line, "[induction]") {
			r.Trace = m[1]
		}
		if strings.Contains(line, "summary:") && strings.Contains(line, "failed assertion") && !inInduction {
			if m := locRe.FindStringSubmatch(line); m != nil {
				n := locLine(m)
				if strings.Contains(line, " step ") {
					r.Failed = append(r.Failed, Loc{m[1], n})
					if s := stepRe.FindStringSubmatch(line); s != nil {
						r.Step, _ = strconv.Atoi(s[1])
					}
				} else if r.Step < 0 && !containsLoc(r.Failed, Loc{m[1], n}) && r.Status == "FAIL" {
					r.Failed = append(r.Failed, Loc{m[1], n})
				}
			}
		}
		if strings.Contains(line, "summary:") && reachedRe.MatchString(line) && !strings.Contains(line, "unreached") {
			if m := locRe.FindStringSubmatch(line); m != nil {
				n := locLine(m)
				hit := CoverHit{Loc: Loc{m[1], n}, Step: -1}
				if s := stepRe.FindStringSubmatch(line); s != nil {
					hit.Step, _ = strconv.Atoi(s[1])
				}
				if !reachedAt(r.Reached, hit.Loc) {
					r.Reached = append(r.Reached, hit)
				}
			}
		}
		if m := coverTrace.FindStringSubmatch(line); m != nil {
			// The trace line comes before the covers it reached.
			r.Trace = m[1]
		}
		if strings.Contains(line, "summary: unreached cover statements:") {
			inUnreached = true
			continue
		}
		if strings.Contains(line, "summary:") && (inUnreached || unreachedRe.MatchString(line)) {
			if m := locRe.FindStringSubmatch(line); m != nil && (inUnreached || strings.Contains(line, "unreached")) {
				n := locLine(m)
				r.Unreached = append(r.Unreached, Loc{m[1], n})
				continue
			}
			inUnreached = false
		}
	}
	for i := range r.Reached {
		r.Reached[i].Trace = coverTraceFor(log, r.Reached[i].Loc)
	}
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	r.LogTail = strings.Join(lines, "\n")
	return r
}

// coverTraceFor finds the trace listed just before the line reaching loc.
func coverTraceFor(log string, loc Loc) string {
	trace := ""
	for _, line := range strings.Split(log, "\n") {
		if m := coverTrace.FindStringSubmatch(line); m != nil {
			trace = m[1]
		}
		if strings.Contains(line, "summary:") && reachedRe.MatchString(line) && !strings.Contains(line, "unreached") {
			if m := locRe.FindStringSubmatch(line); m != nil {
				n := locLine(m)
				if m[1] == loc.File && n == loc.Line {
					return trace
				}
			}
		}
	}
	return ""
}

func reachedAt(hs []CoverHit, l Loc) bool {
	for _, h := range hs {
		if h.Loc == l {
			return true
		}
	}
	return false
}

// withFullSummary adds the rest of a cover summary to the log. sby lists
// only the first five cover traces in logfile.txt ("and 1 further trace") and
// writes the whole summary to the task's status file (PASS, FAIL, ...).
func withFullSummary(log, taskDir, taskName string) string {
	if !strings.Contains(log, "further trace") {
		return log
	}
	for _, st := range []string{"PASS", "FAIL", "UNKNOWN", "TIMEOUT", "ERROR"} {
		b, err := os.ReadFile(filepath.Join(taskDir, st))
		if err != nil {
			continue
		}
		var add strings.Builder
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "cover trace: ") {
				line = "cover trace: " + taskName + "/" + strings.TrimPrefix(line, "cover trace: ")
			} else if !strings.HasPrefix(line, "reached cover statement") {
				continue
			}
			add.WriteString("SBY 0:00:00 [" + taskName + "] summary: " + line + "\n")
		}
		return log + add.String()
	}
	return log
}

func containsLoc(ls []Loc, l Loc) bool {
	for _, x := range ls {
		if x == l {
			return true
		}
	}
	return false
}

// Runner runs SymbiYosys.
type Runner struct {
	Sby     string        // command, such as "sby" or "yowasp-sby"
	Args    []string      // extra arguments, such as --yosys yowasp-yosys
	Timeout time.Duration // time limit for each task
	Jobs    int           // tasks run side by side (sby -j); 0 or 1 runs them one at a time
	// Exec, when set, runs SymbiYosys instead of a local process: argv[0] is
	// Sby, and dir is the folder it must run in (every path in the .sby file
	// is relative to it). A program that keeps tools in a container uses it.
	// The error means the command could not run at all; an exit code other
	// than 0 is not an error.
	Exec func(ctx context.Context, dir string, argv []string) (output string, err error)
}

// wholeRunLimit is how long a run of n tasks may take before it is stopped:
// one Timeout per round of Jobs tasks, plus one Timeout for setup and slack.
func (r Runner) wholeRunLimit(n int) time.Duration {
	jobs := r.Jobs
	if jobs < 1 {
		jobs = 1
	}
	rounds := (n + jobs - 1) / jobs
	return r.Timeout * time.Duration(rounds+1)
}

// ErrSetup means SymbiYosys could not run at all, as opposed to a proof
// that did not pass.
var ErrSetup = errors.New("SymbiYosys could not run")

// Run runs the tasks of dir/sbyFile and returns each task's result. The
// work folders are named <sbyFile without .sby>_<task>.
func (r Runner) Run(dir, sbyFile string, tasks []string) (map[string]TaskResult, string, error) {
	if len(tasks) == 0 {
		return map[string]TaskResult{}, "", nil
	}
	if r.Exec == nil {
		if _, err := exec.LookPath(r.Sby); err != nil {
			return nil, "", fmt.Errorf("%w: %s not found (install SymbiYosys or pass --sby)", ErrSetup, r.Sby)
		}
	}
	base := strings.TrimSuffix(sbyFile, ".sby")
	for _, t := range tasks {
		_ = os.RemoveAll(filepath.Join(dir, base+"_"+t))
	}
	ctx := context.Background()
	if r.Timeout > 0 {
		// The .sby file limits each task to Timeout; this is only a safety
		// net for the whole run, which holds len(tasks) tasks, Jobs at a time.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.wholeRunLimit(len(tasks)))
		defer cancel()
	}
	args := append([]string{}, r.Args...)
	if r.Jobs > 1 {
		args = append(args, "-j", strconv.Itoa(r.Jobs))
	}
	args = append(args, "-f", sbyFile)
	args = append(args, tasks...)
	var out bytes.Buffer
	var runErr error
	if r.Exec != nil {
		text, err := r.Exec(ctx, dir, append([]string{r.Sby}, args...))
		if err != nil {
			return nil, text, fmt.Errorf("%w: %v", ErrSetup, err)
		}
		out.WriteString(text)
	} else {
		cmd := exec.CommandContext(ctx, r.Sby, args...)
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = &out, &out
		runErr = cmd.Run()
	}
	results := map[string]TaskResult{}
	for _, t := range tasks {
		log, err := os.ReadFile(filepath.Join(dir, base+"_"+t, "logfile.txt"))
		if err != nil {
			res := TaskResult{Task: t, Status: "ERROR", Step: -1, LogTail: tail(out.String())}
			if ctx.Err() != nil {
				res.Status = "TIMEOUT"
			}
			results[t] = res
			continue
		}
		res := Parse(t, withFullSummary(string(log), filepath.Join(dir, base+"_"+t), base+"_"+t))
		if res.Trace != "" {
			res.Trace = filepath.ToSlash(res.Trace)
		}
		results[t] = res
	}
	if runErr != nil && len(results) == 0 {
		return nil, out.String(), fmt.Errorf("%w: %v", ErrSetup, runErr)
	}
	return results, out.String(), nil
}

func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	return strings.Join(lines, "\n")
}

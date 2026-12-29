package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args ...string) (int, string) {
	var out bytes.Buffer
	code := run(args, &out, &out)
	return code, out.String()
}

func TestCheck(t *testing.T) {
	code, out := runCLI("check", "../../examples/demo")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{"fifo", "stream_buffer", "mul8"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
}

func TestLowerWritesFilesWithoutRunning(t *testing.T) {
	dir := t.TempDir()
	code, out := runCLI("lower", "-o", dir, "../../examples/demo")
	if code != 0 || !strings.Contains(out, "NOT RUN") {
		t.Fatalf("lower generates without proving and ends with 0, got %d:\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "fifo", "fifo_svc_check.sv")); err != nil {
		t.Fatal(err)
	}
}

func TestPrompt(t *testing.T) {
	code, out := runCLI("prompt", "fifo", "../../examples/demo")
	if code != 0 || !strings.Contains(out, "no_write_when_full") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestBadInputIsSetupError(t *testing.T) {
	if code, _ := runCLI("check", t.TempDir()); code != 3 {
		t.Errorf("empty folder: exit %d, want 3", code)
	}
	if code, _ := runCLI("frobnicate"); code != 3 {
		t.Errorf("unknown command: exit %d, want 3", code)
	}
}

func TestMissingSbyIsReported(t *testing.T) {
	code, out := runCLI("compile", "-sby", "no-such-sby", "-o", t.TempDir(), "-only", "mul8", "../../examples/demo")
	if code == 0 || !strings.Contains(out, "no-such-sby") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

package contract

import (
	"strings"
	"testing"
)

const counterSrc = `// A counter with a contract.
module counter (
  input  logic       clk,
  input  logic       rst,
  input  logic       en,
  output logic [3:0] q
);
  always_ff @(posedge clk) if (rst) q <= 0; else if (en && q != 4'd9) q <= q + 4'd1;
endmodule

contract counter {
  clock clk;
  reset rst;
  ghost [3:0] seen { reset 0; next en && seen != 4'd9 ? seen + 4'd1 : seen; }
  requires enable_sometimes { en || !en }
  ensures never_past_nine { q <= 4'd9 }
  ensures counts_up { en && q != 4'd9 => q == old(q) + 4'd1 }
  ensures starts_at_zero { reset => q == 0 }
  ensures moves_soon { en ~> q != old(q) || q == 4'd9 within 2 }
  invariant same_as_ghost { q == seen }
  cover reaches_nine { q == 4'd9 }
}
`

// load parses a .svc file and binds every contract to its module header.
func load(t *testing.T, src string) (string, []*Contract) {
	t.Helper()
	sv, cs, _, err := ParseFile("t.svc", src)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	for _, c := range cs {
		ports, _, err := HeaderPorts(sv, c.Module)
		if err != nil {
			t.Fatalf("HeaderPorts: %v", err)
		}
		if err := c.Bind(ports); err != nil {
			t.Fatalf("Bind: %v", err)
		}
	}
	return sv, cs
}

func bindErr(src string) error {
	sv, cs, _, err := ParseFile("t.svc", src)
	if err != nil {
		return err
	}
	for _, c := range cs {
		ports, _, err := HeaderPorts(sv, c.Module)
		if err != nil {
			return err
		}
		if err := c.Bind(ports); err != nil {
			return err
		}
	}
	return nil
}

func TestSplitKeepsLineNumbers(t *testing.T) {
	sv, blocks, err := Split(counterSrc)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 {
		t.Fatalf("want 1 contract block, got %d", len(blocks))
	}
	if got, want := strings.Count(sv, "\n"), strings.Count(counterSrc, "\n"); got != want {
		t.Fatalf("stripped file has %d lines, source has %d", got, want)
	}
	if strings.Contains(sv, "contract counter") || strings.Contains(sv, "ensures") {
		t.Fatalf("contract text left in the SystemVerilog:\n%s", sv)
	}
	if blocks[0].FirstLine != 11 {
		t.Fatalf("contract starts on line %d, want 11", blocks[0].FirstLine)
	}
	if !strings.Contains(sv, "endmodule") {
		t.Fatal("module text was removed")
	}
}

func TestPlainSystemVerilogIsValid(t *testing.T) {
	src := "module m(input logic a, output logic b);\n  // contract in a comment { }\n  assign b = a;\nendmodule\n"
	sv, cs, _, err := ParseFile("m.sv", src)
	if err != nil {
		t.Fatal(err)
	}
	if sv != src || len(cs) != 0 {
		t.Fatalf("plain SystemVerilog changed: %d contracts, text %q", len(cs), sv)
	}
}

func TestContractWordInsideModuleIsNotABlock(t *testing.T) {
	src := "module m(input logic contract_in, output logic b);\n  assign b = contract_in;\nendmodule\n"
	_, cs, _, err := ParseFile("m.sv", src)
	if err != nil || len(cs) != 0 {
		t.Fatalf("got %d contracts, err %v", len(cs), err)
	}
}

func TestHeaderPorts(t *testing.T) {
	sv, _, _ := Split(counterSrc)
	ports, ansi, err := HeaderPorts(sv, "counter")
	if err != nil || !ansi {
		t.Fatalf("HeaderPorts: ansi=%v err=%v", ansi, err)
	}
	want := []struct {
		name  string
		dir   Dir
		width int
	}{{"clk", In, 1}, {"rst", In, 1}, {"en", In, 1}, {"q", Out, 4}}
	if len(ports) != len(want) {
		t.Fatalf("got %d ports, want %d", len(ports), len(want))
	}
	for i, w := range want {
		if ports[i].Name != w.name || ports[i].Dir != w.dir || ports[i].Width() != w.width {
			t.Errorf("port %d = %s %s %d bits, want %s %s %d", i, ports[i].Name, ports[i].Dir, ports[i].Width(), w.name, w.dir, w.width)
		}
	}
}

func TestParseAndLower(t *testing.T) {
	_, cs := load(t, counterSrc)
	c := cs[0]
	if c.Module != "counter" || c.Clock != "clk" || c.Reset != "rst" || c.ResetLow {
		t.Fatalf("header wrong: %+v", c)
	}
	if n := len(c.Goals()); n != 5 {
		t.Errorf("want 5 goals (4 ensures + 1 invariant), got %d", n)
	}
	if n := len(c.Assumptions()); n != 1 {
		t.Errorf("want 1 requires, got %d", n)
	}
	if n := len(c.Covers()); n != 1 {
		t.Errorf("want 1 cover, got %d", n)
	}
	forms := map[string]Form{}
	for _, cl := range c.Clauses {
		forms[cl.Name] = cl.Form
	}
	for name, want := range map[string]Form{
		"never_past_nine": Always, "counts_up": Next, "starts_at_zero": AfterReset,
		"moves_soon": Within, "same_as_ghost": Always, "reaches_nine": Always,
	} {
		if forms[name] != want {
			t.Errorf("%s: form %v, want %v", name, forms[name], want)
		}
	}
	for _, cl := range c.Clauses {
		if cl.Name == "counts_up" && !strings.Contains(cl.Cons, "$past(q)") {
			t.Errorf("old(q) not lowered to $past(q): %q", cl.Cons)
		}
		if cl.Name == "moves_soon" && cl.N != 2 {
			t.Errorf("within 2 read as %d", cl.N)
		}
	}
}

func TestContractWithOwnPortsMustMatchHeader(t *testing.T) {
	good := `module inv(input logic a, output logic y); assign y = !a; endmodule
contract inv {
  clock none; reset none;
  input a; output y;
  ensures flips { y == !a }
}`
	if err := bindErr(good); err != nil {
		t.Fatalf("matching ports refused: %v", err)
	}
	bad := strings.Replace(good, "output y;", "output [1:0] y;", 1)
	if err := bindErr(bad); err == nil || !strings.Contains(err.Error(), "bits") {
		t.Fatalf("width mismatch not caught: %v", err)
	}
}

func TestErrors(t *testing.T) {
	head := "module m(input logic clk, input logic rst, input logic a, output logic y); endmodule\n"
	cases := []struct{ name, body, want string }{
		{"unknown name", "ensures e { z == 1 }", "unknown name"},
		{"duplicate clause", "ensures e { y } ensures e { a }", "used twice"},
		{"two arrows", "ensures e { a -> y -> a }", "once"},
		{"cover with arrow", "cover c { a -> y }", "plain condition"},
		{"within too big", "ensures e { a ~> y within 5000 }", "from 1 to"},
		{"within missing", "ensures e { a ~> y }", "within N"},
		{"old on the left", "ensures e { old(a) => y }", "old()"},
		{"reserved prefix", "ensures svc_x { y }", "svc_"},
		{"unknown reference", "ensures e { equiv nope }", "not declared"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "contract m {\n  clock clk;\n  reset rst;\n  " + tc.body + "\n}\n"
			err := bindErr(src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestErrorHasSourceLine(t *testing.T) {
	src := "module m(input logic clk, output logic y); endmodule\n\ncontract m {\n  clock clk;\n  reset none;\n  ensures e { nope }\n}\n"
	err := bindErr(src)
	if err == nil || !strings.Contains(err.Error(), "t.svc:6") {
		t.Fatalf("want an error at t.svc:6, got %v", err)
	}
}

func TestClockMustBeInput(t *testing.T) {
	src := "module m(input logic a, output logic clk); endmodule\ncontract m { clock clk; reset none; ensures e { clk } }\n"
	if err := bindErr(src); err == nil || !strings.Contains(err.Error(), "1-bit input") {
		t.Fatalf("output clock accepted: %v", err)
	}
}

func TestActiveLowReset(t *testing.T) {
	src := "module m(input logic clk, input logic rst_n, output logic y); endmodule\ncontract m { clock clk; reset rst_n active_low; ensures e { reset => !y } }\n"
	_, cs := load(t, src)
	if !cs[0].ResetLow {
		t.Fatal("active_low not read")
	}
}

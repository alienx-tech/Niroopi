package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibraryLoads(t *testing.T) {
	lib := Library()
	for _, n := range []string{"axi4", "axi4_lite", "axi4_stream", "apb"} {
		if lib[n] == nil || len(lib[n].Rules) == 0 {
			t.Fatalf("built-in protocol %s missing or empty", n)
		}
	}
}

const streamIn = `module sink (
  input  logic       clk,
  input  logic       rst,
  input  logic       s_tvalid,
  output logic       s_tready,
  input  logic [7:0] s_tdata
);
  assign s_tready = 1'b1;
endmodule
`

func kinds(c *Contract) map[string]Kind {
	m := map[string]Kind{}
	for _, cl := range c.Clauses {
		m[cl.Name] = cl.Kind
	}
	return m
}

func TestUsePicksRulesByRole(t *testing.T) {
	_, cs := load(t, streamIn+"contract sink { clock clk; reset rst; use axi4_stream as subordinate on s_; }\n")
	k := kinds(cs[0])
	if k["s_data_held_until_ready"] != Requires || k["s_valid_held_until_ready"] != Requires {
		t.Errorf("a subordinate relies on the manager's rules: %v", k)
	}
	if _, ok := k["s_last_held_until_ready"]; ok {
		t.Error("a rule on an optional signal the module lacks must be skipped")
	}
	if k["s_transfer"] != Cover {
		t.Errorf("protocol covers are kept: %v", k)
	}
	for _, cl := range cs[0].Clauses {
		if cl.Name == "s_data_held_until_ready" {
			if !strings.Contains(cl.Cons, "$past(s_tdata)") || cl.From != "axi4_stream as subordinate on s_" {
				t.Errorf("clause %+v", cl)
			}
		}
	}

	src := `module src (input logic clk, input logic rst, output logic m_tvalid, input logic m_tready, output logic [7:0] m_tdata, output logic m_tlast);
endmodule
contract src { clock clk; reset rst; use axi4_stream as manager on m_; }
`
	_, cs = load(t, src)
	k = kinds(cs[0])
	if k["m_data_held_until_ready"] != Ensures || k["m_last_held_until_ready"] != Ensures {
		t.Errorf("a manager promises its own rules: %v", k)
	}
}

func TestLiteGhostsArePrefixed(t *testing.T) {
	sv := `module r (
  input logic clk, input logic rst,
  input logic a_awvalid, output logic a_awready, input logic [3:0] a_awaddr,
  input logic a_wvalid, output logic a_wready, input logic [31:0] a_wdata,
  output logic a_bvalid, input logic a_bready, output logic [1:0] a_bresp,
  input logic a_arvalid, output logic a_arready, input logic [3:0] a_araddr,
  output logic a_rvalid, input logic a_rready, output logic [31:0] a_rdata, output logic [1:0] a_rresp
);
endmodule
contract r {
  clock clk; reset rst;
  use axi4_lite as subordinate on a_;
  ensures one_write { a_aw_open <= 1 }
}
`
	_, cs := load(t, sv)
	c := cs[0]
	names := map[string]bool{}
	for _, g := range c.Ghosts {
		names[g.Name] = true
	}
	if !names["a_aw_open"] || !names["a_w_open"] || !names["a_ar_open"] {
		t.Fatalf("ghosts %v", names)
	}
	k := kinds(c)
	if k["a_b_only_after_write"] != Ensures || k["a_aw_held_until_ready"] != Requires || k["one_write"] != Ensures {
		t.Errorf("kinds %v", k)
	}
	for _, g := range c.Ghosts {
		if g.Name == "a_aw_open" && !strings.Contains(g.Next, "a_awvalid && a_awready") {
			t.Errorf("ghost next %q", g.Next)
		}
	}
}

func TestUseErrors(t *testing.T) {
	cases := []struct{ name, use, want string }{
		{"unknown protocol", "use axi9 as manager on s_;", "unknown protocol"},
		{"wrong role", "use axi4_stream as manager on s_;", "must be an output"},
		{"missing port", "use axi4_stream as subordinate on x_;", "no port x_tvalid"},
		{"bad role word", "use axi4_stream as master on s_;", "manager or subordinate"},
		{"prefix twice", "use axi4_stream as subordinate on s_; use axi4_stream as subordinate on s_;", "used twice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := bindErr(streamIn + "contract sink { clock clk; reset rst; " + tc.use + " }\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestFixedWidthIsChecked(t *testing.T) {
	sv := strings.Replace(`module r (
  input logic clk, input logic rst,
  input logic a_awvalid, output logic a_awready, input logic [3:0] a_awaddr,
  input logic a_wvalid, output logic a_wready, input logic [31:0] a_wdata,
  output logic a_bvalid, input logic a_bready, output logic [1:0] a_bresp,
  input logic a_arvalid, output logic a_arready, input logic [3:0] a_araddr,
  output logic a_rvalid, input logic a_rready, output logic [31:0] a_rdata, output logic [1:0] a_rresp
);
endmodule
contract r { clock clk; reset rst; use axi4_lite as subordinate on a_; }
`, "output logic [1:0] a_bresp", "output logic [2:0] a_bresp", 1)
	if err := bindErr(sv); err == nil || !strings.Contains(err.Error(), "2 bits") {
		t.Fatalf("got %v", err)
	}
}

func TestProjectProtocol(t *testing.T) {
	src := `protocol pulse {
  // A request line and its acknowledge.
  signal req from manager;
  signal ack from subordinate;
  rule req_held by manager { req && !ack => req }
  rule ack_only_on_req by subordinate { ack -> req }
}
module ackr (input logic clk, input logic rst, input logic p_req, output logic p_ack);
  assign p_ack = p_req;
endmodule
contract ackr { clock clk; reset rst; use pulse as subordinate on p_; }
`
	sv, cs, ps, err := ParseFile("t.svc", src)
	if err != nil || len(ps) != 1 || len(cs) != 1 {
		t.Fatalf("ps %d cs %d err %v", len(ps), len(cs), err)
	}
	if ps[0].Doc != "A request line and its acknowledge." {
		t.Errorf("doc %q", ps[0].Doc)
	}
	if strings.Contains(sv, "rule") {
		t.Error("protocol text left in the SystemVerilog")
	}
	ports, _, _ := HeaderPorts(sv, "ackr")
	cs[0].UseProtocols(map[string]*Protocol{"pulse": ps[0]})
	if err := cs[0].Bind(ports); err != nil {
		t.Fatal(err)
	}
	k := kinds(cs[0])
	if k["p_req_held"] != Requires || k["p_ack_only_on_req"] != Ensures {
		t.Errorf("kinds %v", k)
	}
}

func TestProtocolUnknownName(t *testing.T) {
	_, _, _, err := ParseFile("t.svc", "protocol x { signal a from manager; rule r by manager { a && b } }\n")
	if err == nil || !strings.Contains(err.Error(), `unknown name "b"`) {
		t.Fatalf("got %v", err)
	}
}

func TestAXI4AndAPBRoles(t *testing.T) {
	for _, tc := range []struct {
		file string
		want map[string]Kind
		none []string
	}{
		{"axi_ram.svc", map[string]Kind{
			"s_axi_rlast_on_last_beat": Ensures, "s_axi_wlast_on_last_beat": Requires,
			"s_axi_bid_held_until_ready": Ensures, "s_axi_aw_wrap_length_legal": Requires,
			"s_axi_wstrb_held_until_ready": Requires,
		}, []string{"s_axi_awuser_held_until_ready", "s_axi_ruser_held_until_ready"}},
		{"apb_timer.svc", map[string]Kind{
			"s_apb_access_held_until_ready": Requires, "s_apb_request_held": Requires,
			"load_reads_back": Ensures,
		}, []string{"s_apb_pstrb_held"}},
		{"axil_to_apb.svc", map[string]Kind{
			"m_apb_access_held_until_ready": Ensures, "s_axil_b_only_after_write": Ensures,
			"s_axil_aw_held_until_ready": Requires,
		}, nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("..", "..", "examples", "axi", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			_, cs := load(t, string(src))
			k := kinds(cs[0])
			for n, want := range tc.want {
				if got, ok := k[n]; !ok || got != want {
					t.Errorf("%s: got %v (present %v), want %v", n, got, ok, want)
				}
			}
			for _, n := range tc.none {
				if _, ok := k[n]; ok {
					t.Errorf("%s should be skipped (optional signal missing)", n)
				}
			}
		})
	}
}

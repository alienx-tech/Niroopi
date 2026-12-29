# Niroopi

Contracts for SystemVerilog modules, proved at compile time.

[Watch the 1-minute Niroopi FIFO demo (MP4)](docs/media/niroopi-fifo-demo.mp4)

[New here? Read the step-by-step guide](GUIDE.md)

Niroopi is a superset of SystemVerilog, the way TypeScript sits on
JavaScript. A `.svc` file is ordinary SystemVerilog plus `contract` blocks.
Plain `.sv` files are valid input and pass through untouched. `niroopi
compile` turns each contract into standard SystemVerilog assertions (SVA) and
proves them with SymbiYosys, module by module. A module that uses a contracted
child is proved against the child's contract, not its RTL (assume-guarantee),
so proofs stay small as the design grows.

```systemverilog
module fifo ( input logic clk, rst, wr_en, rd_en, ... output logic full, empty, ... );
  ...
endmodule

contract fifo {
  clock clk;
  reset rst;

  ghost [4:0] count { reset 0; next count + (wr_en && !full) - (rd_en && !empty); }

  requires no_write_when_full { full -> !wr_en }      // how inputs arrive
  ensures  never_overflows    { count <= 16 }         // what the module promises
  ensures  full_flag          { full == (count == 16) }
  ensures  reset_empties      { reset => empty && !full }
  ensures  head_is_stable     { !empty && !rd_en => rd_data == old(rd_data) }
  cover    fills_up           { full }
}
```

```
$ niroopi compile examples/demo
fifo
  PROVED    ensures never_overflows (abc pdr)
  PROVED    ensures full_flag (abc pdr)
  PROVED    ensures reset_empties (k-induction, k=20)
  ...
stream_buffer
  uses fifo through its contract
  PROVED    ensures space_comes_back (k-induction, k=20)
  PROVED    requires fifo.no_write_when_full (k-induction, k=20)
  ...
15/15 goals and 2/2 obligations proved; 0 failed, 0 bounded, 0 unknown, 0 not run; 7/7 covers reached
report: examples/demo/niroopi_build/report.md
```

## Interface contracts: the AXI library

Most IPs talk over a standard bus, and the bus rules are the same for every
IP. Niroopi has them built in, so a contract attaches them in one line per
interface instead of writing them out:

```systemverilog
contract axis_fifo {
  clock clk;
  reset rst;
  use axi4_stream as subordinate on s_axis_;   // the input side
  use axi4_stream as manager     on m_axis_;   // the output side
  ensures holds_at_most_four { held <= 4 }      // the IP's own behaviour
}
```

`use <protocol> as manager|subordinate on <prefix>;` matches the module's
ports by prefix plus the protocol's signal names (`s_axis_tvalid`, ...), checks
their direction and fixed widths, and expands every rule of the protocol:
rules the module's side promises become `ensures`, rules the other side
promises become `requires`. Rules on optional signals the module does not have
are left out. The protocol's ghosts are added under the same prefix, so the
IP's own clauses can use them (`s_axil_aw_open`).

Built in (`niroopi protocols` lists them, `niroopi protocols axi4_lite`
shows every rule):

| Protocol | Rules |
|---|---|
| `axi4_stream` | VALID low after reset; VALID and every payload signal (TDATA, TLAST, TKEEP, TSTRB, TUSER, TID, TDEST) held until READY; a cover for a transfer |
| `axi4_lite` | the same for the AW, W and AR channels (manager) and the B and R channels (subordinate); a write response only after both the address and the data were accepted; read data only after a read address was accepted; covers for a finished write and read |
| `axi4` | full AXI4 with bursts: everything in `axi4_lite` for all five channels and every payload signal (LEN, SIZE, BURST, LAST, optional ID, LOCK, CACHE, PROT, QOS, REGION, USER, STRB); legal burst types and WRAP lengths; WLAST on the last write beat and RLAST on the last read beat; a write response only after the last write beat |
| `apb` | APB3/APB4: PSEL and PENABLE low after reset; a setup cycle, then access cycles until PREADY; PENABLE drops after the transfer; address, direction, write data, PSTRB and PPROT held for the whole transfer; covers for a write, a read and a wait state |

Limits: the WLAST/RLAST beat rules are checked while one burst of that kind
is in flight (with more in flight only the handshake and ordering rules are
checked); ID ordering, the 4 KB boundary rule, exclusive access and AXI5 are
not in the library; APB has no hard rule for the subordinate, so an APB
subordinate proves its own behaviour with its own clauses; nothing checks
liveness (that a request is answered eventually). A project can define its
own protocols in any `.svc` file with the same syntax:

```
protocol pulse {
  // A request line and its acknowledge.
  signal req from manager;
  signal ack from subordinate;
  optional signal [3:0] tag from manager;
  ghost [7:0] open { reset 0; next open + (req && ack); }
  rule req_held by manager { req && !ack => req }
  rule ack_only_on_req by subordinate { ack -> req }
  cover handshake { req && ack }
}
```

The interface rules say nothing about what the IP does with the data; that
still needs the IP's own clauses. The examples:

| IP | Folder | Interfaces | Broken copy in `examples/axi_broken` |
|---|---|---|---|
| `axil_regs`, four registers | `examples/axi` | `axi4_lite` subordinate | write response before the write data; caught by `b_only_after_write` |
| `axis_fifo`, 4-entry FIFO | `examples/axi` | `axi4_stream` subordinate in, manager out | |
| `axi_ram`, 8-word RAM with bursts and IDs | `examples/axi` | `axi4` subordinate | RLAST one beat early; caught by `rlast_on_last_beat` |
| `apb_timer`, down-counting timer | `examples/axi` | `apb` subordinate | |
| `axil_to_apb`, bridge | `examples/axi` | `axi4_lite` subordinate in, `apb` manager out | ends the APB access without waiting for PREADY; caught by `access_held_until_ready` |

They prove with `--depth 10 --timeout 2m`: the five IPs take about 15 minutes on 4 cores (50 of 50 rules proved, report in `docs/axi-report.md`), and the three broken copies about 18 minutes (each bug caught within 6 cycles, report in `docs/axi-broken-report.md`).

## What each status means

| Status | Meaning |
|---|---|
| PROVED | Holds in every reachable state for every input that meets the `requires`, at any depth (k-induction or abc pdr). |
| FAILED | A counterexample exists. The report gives the cycle and a `.vcd` waveform. |
| BOUNDED | No failure in the first `--depth` cycles, but not proved for all time. |
| UNKNOWN | The tools gave no answer (time limit). |
| ERROR | The tools could not run this check; the report gives the reason. |
| REACHED / UNREACHED | For covers: the state can or cannot be reached. |
| ASSUMED | A `requires`: trusted in this module's own proof, proved at each parent. |

Every module also gets an automatic cover, `requires_are_satisfiable`, which
asks for a run of several cycles out of reset that meets every `requires`. If
it is unreachable, the requires contradict each other and every proof of that
module is vacuous; the compile fails.

## Contract syntax

```
contract <module> {
  clock <port> | none;                       // none: combinational ($global_clock)
  reset <port> [active_high | active_low] | none;
  input  [m:l] a, b;                         // optional; read from the ANSI header if left out
  output [m:l] y;
  ghost [m:l] g { reset <const>; next <expr>; }   // proof-only state
  use <protocol> as manager|subordinate on <prefix>;   // an interface contract
  reference <module> in "file.sv";           // a reference model, for equiv
  requires  <name> { <body> }
  ensures   <name> { <body> }
  invariant <name> { <body> }
  cover     <name> { <expr> }
}
```

A body is one of:

| Form | Meaning |
|---|---|
| `E` | `E` holds every cycle (out of reset). |
| `A -> B` | In any cycle where `A` holds, `B` holds in the same cycle. |
| `A => B` | If `A` held in the previous cycle, `B` holds now. `old(x)` on the right is `x` in the previous cycle. |
| `reset => B` | `B` holds in the first cycle after reset. |
| `A ~> B within N` | Every time `A` holds, `B` holds within `N` cycles (1 to 1024). |
| `equiv R` / `equiv R on a, b` | Every output (or the listed ones) equals reference model `R` on the same inputs. |

Expressions are SystemVerilog expressions over ports, ghosts and constants,
plus `old()`, `$stable`, `$rose`, `$fell`, `$countones`, `$onehot`, `$onehot0`,
`$signed` and `$unsigned`. Names starting with `svc_` are reserved.

The RTL itself may not contain `assume`, `restrict` or `any*`/`all*`
constants: they would change what the proof means. Helper `assert`s are
welcome under `` `ifdef FORMAL ``; they are proved along with every goal.

## How it is proved

For each contracted module, children first:

1. The `.svc` file is split into plain SystemVerilog (contract text blanked so
   line numbers stay the same) and the contract.
2. A checker module (`<m>_svc_check.sv`) watches every port. `requires` become
   `assume`s, each `ensures`/`invariant` becomes an `assert` behind its own
   `` `ifdef ``, covers become `cover`s. A top (`<m>_svc_top.sv`) puts the
   design and the checker side by side with free inputs.
3. SymbiYosys runs one task per goal, so each clause gets its own answer:
   `smtbmc z3` (bounded check plus k-induction) first, then `abc pdr` for any
   goal that k-induction could not close.
4. Each contracted child the module instantiates is replaced by a stub
   (`<child>_svc_stub.sv`) with the same name and ports: its outputs are free,
   limited only by the child's `ensures`, which are assumed. The child's
   `requires` become obligations the parent must prove (`o_<child>_<i>` tasks).
   This is sound only if the child's own contract is proved; the report says so
   for every child it used. `--flat` proves the parent with the real child
   instead.

## Commands

```
niroopi check   [folder]            parse and check contracts, run nothing
niroopi lower   [-o out] [folder]   write the SystemVerilog, SVA and .sby files only
niroopi compile [flags] [folder]    lower and prove; writes out/report.md and report.json
niroopi prompt  <module> [folder]   print a prompt asking an RTL agent to meet a contract
niroopi protocols [name]            list the built-in interface contracts, or show one
```

| Flag | Default | |
|---|---|---|
| `-o` | `<folder>/niroopi_build` | build folder |
| `-depth` | 20 | bounded depth, and k for k-induction |
| `-cover-depth` | depth+10 | how far covers may search |
| `-solver` | z3 | SMT solver for smtbmc |
| `-no-pdr` | | do not retry unclosed proofs with abc pdr |
| `-flat` | | prove parents with real children, not contracts |
| `-only` | | prove only these modules (repeatable); others are still generated |
| `-sby` | sby | SymbiYosys command |
| `-sby-arg` | | extra argument for sby, repeatable |
| `-timeout` | 10m | time limit for each SymbiYosys run |
| `-j` | CPUs | proof tasks run side by side |

Exit codes: 0 everything proved and every cover reached; 1 something failed,
a cover was unreachable or a check could not run; 2 partly proved (bounded or
unknown); 3 bad input or setup.

## Using Niroopi from Go

Niroopi stays a standalone tool, and other Go programs can also use it as a library through the `svc` package (`niroopi/svc`): `svc.Load(dir)` reads a folder, `svc.Compile(project, options)` lowers and proves it and returns the same report as `report.json`. Set `svc.Runner.Exec` to run SymbiYosys your own way, for example inside a container; when it is nil, Niroopi starts SymbiYosys on this machine. For a local checkout in a sibling directory, add `replace niroopi => ../niroopi` to the consuming module’s `go.mod`.

## Setup

Go 1.26 to build. To prove: SymbiYosys, Yosys, yosys-abc and z3, from one
matching release. Mixing versions breaks in odd ways (an `sby` from one Yosys
release with `yosys-smtbmc` from another fails to parse its own output).

```
go build -o bin/niroopi ./cmd/niroopi
```

With the OSS CAD Suite installed, `bin/niroopi compile examples/demo` is
all. Without it, the pip packages work:

```
python3 -m venv .venv && .venv/bin/pip install 'yowasp-yosys==0.33.*' z3-solver
PATH=$PWD/.venv/bin:$PATH bin/niroopi compile \
  -sby yowasp-sby -sby-arg=--yosys -sby-arg=yowasp-yosys \
  -sby-arg=--smtbmc -sby-arg=yowasp-yosys-smtbmc \
  -sby-arg=--abc -sby-arg=/usr/bin/yosys-abc examples/demo
```

(`yosys-abc` from Debian's `yosys` package, version 0.33, matches.) The
`Dockerfile` pins the same set.

## Tests

```
go test ./...                                   # fast; a fake sby stands in for the tools
go test -tags formal ./internal/project/        # real SymbiYosys on the examples (minutes)
```

`examples/broken` is the demo FIFO with one bug (`full` one entry early); its
`full_flag` goal fails with a waveform.

## Contributions

All contributions are welcome, including first-time contributions. Found a
confusing error message, a missing example, or a contract that behaves
unexpectedly? A short report, a documentation fix, or a small test case can
help everyone who uses Niroopi.

See the [contribution guide](CONTRIBUTING.md) to report an issue, try the
examples locally, or open a pull request.

## Where the design comes from

The contract model follows Anthropic's Rattle language
(<https://github.com/anthropics/rattle>, its README and GUIDE), adapted to
hardware. No Rattle code is used.

| Rattle | Niroopi |
|---|---|
| `requires { P }` | `requires`: assumed in the module's proof, proved at each caller |
| `ensures { Q }` | `ensures` / `invariant`: proved, each on its own |
| `x.old` | `old(x)`, lowered to `$past(x)` |
| `ghost` fields and models | `ghost` registers that exist only in the proof |
| named proof goals; the build fails unless every proof checks | one SymbiYosys task per clause; the compile exits non-zero |
| callers see only the contract | parents are proved against the child's stub |
| axioms and foreign contracts are trusted | `requires` and reference models are trusted, and the report lists them |

See `docs/design.md` for the reasoning and the known limits.

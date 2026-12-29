# Design notes

## Goal

A person writes, per module, what the module may assume about its inputs and
what it promises about its outputs. A tool proves the promise, or shows the
cycle where it breaks, without the person writing SVA or SymbiYosys files.
The same contract is what an RTL-writing agent is asked to meet
(`niroopi prompt`), and what a parent module relies on.

## Why a superset and not a new language

Hardware teams already have SystemVerilog, simulators and synthesis flows. A
`.svc` file is SystemVerilog plus `contract` blocks at file scope, so:

- every existing `.sv` file is valid input;
- lowering is a split, not a translation: the RTL text is kept byte for byte
  with the contract blanked out, so line numbers in tool messages still point
  at the source;
- the output is standard SystemVerilog and SVA that any formal or simulation
  tool can read.

A language of its own can come later; the contract syntax was kept small and
separate from SystemVerilog's grammar so that move stays possible.

## Lowering

Each clause becomes one immediate assertion inside one clocked block of a
checker module bound to the design through a top level. Immediate assertions
inside `always @(posedge clk)` were chosen over concurrent SVA properties
because open-source Yosys reads them reliably; the forms map as:

| Form | Lowered (sketch) |
|---|---|
| `E` | `if (svc_past_valid && !svc_rst) assert(E);` |
| `A -> B` | `assert(!(A) \|\| (B));` |
| `A => B` | `if (svc_past_valid && !$past(svc_rst) && !svc_rst && $past(A)) assert(B');` where `old(x)` in `B` is `$past(x)` |
| `reset => B` | `if (svc_past_valid && $past(svc_rst) && !svc_rst) assert(B);` |
| `A ~> B within N` | a counter of cycles since `A` without `B`; assert it stays below `N` |
| `equiv R` | the reference model instantiated on the same inputs; assert each output equal |

Proofs start in reset (`assume(svc_rst)` in the first cycle). Each goal sits
behind its own define, so one goal never helps prove another by accident and
each gets its own status.

## Assume-guarantee

When module P instantiates contracted child C, P's proof reads a stub module
named C instead of C's RTL. The stub's outputs are `(* anyseq *)`: any value,
any cycle, except as limited by C's `ensures`, which the stub assumes. C's
`requires` are asserted in the stub as P's obligations. This is the standard
argument: C is proved under its requires, P proves it meets them, so the
composition holds. It is only sound because C's own proof is done first and
reported; a parent whose child is not fully proved says so in the report.

One cycle needs care. C's `ensures` were proved while its `requires` hold, so
in the cycle where P first breaks a `requires` they may be false, and assuming
them could hide the break. Each proved goal of a child is therefore proved
again with the `requires` assumed only in earlier cycles (`<C>_steady.sby`).
While proving an obligation, the stub relies on the goals that pass in that
cycle too, and drops the others there. If an obligation then fails, the report
names the promises that were dropped. After the break nothing is assumed.

Limits: a child's internal state is invisible to the parent, so a parent
property that depends on it must be stated in the child's contract (as a
ghost or an output promise). Liveness (`~> within N`) is bounded, so it
composes; unbounded liveness is not supported.

## Engines

`smtbmc` with z3 runs a bounded check and k-induction together. k-induction
often fails to close when a property depends on a relation between registers
that the property does not mention (a ghost counter and the RTL's own
counter). Those goals are retried with `abc pdr`, which finds the needed
invariant itself; in the demo it closes every FIFO goal in seconds. If pdr
also gives no answer the goal is BOUNDED, and the report suggests a helper
assertion under `` `ifdef FORMAL `` in the RTL.

## Interface contracts

A `protocol` block names an interface's signals, says which side drives each,
and lists rules, each promised by one side. `use P as R on prefix;` in a
contract expands the protocol for that port group: the side R promises its
own rules (`ensures`) and relies on the other side's (`requires`). This is
assume-guarantee at the interface level: two modules that each meet the
library on either side of a link meet each other. The protocol's ghost
counters (requests accepted and not answered, beats in the current burst)
are added with the prefix so the IP's own clauses can use them. Rules that
mention an optional signal the module lacks are left out, so one library
serves narrow and wide variants. Built in: `axi4`, `axi4_lite`,
`axi4_stream`, `apb`.

## Known limits

- One clock per module; asynchronous resets are treated as synchronous.
- Ports are read from ANSI headers with number ranges; anything else needs an
  explicit port list in the contract.
- Child instances are found by a pattern match on `<module> <instance> (`,
  not a full elaborator; `generate`d instance arrays are not abstracted.
- Parameters are not handled: contracts are written for one parameter set.
  Names and directions are checked when the files are read. Yosys checks the
  widths during the proof, and a mismatch is an error.
- Reference models and `requires` are trusted, not checked.
- Interface library: no AXI ID ordering, 4 KB boundary, exclusive access or
  AXI5; burst beat rules only while one burst of that kind is in flight;
  outstanding counters wrap at 255; no liveness rules.

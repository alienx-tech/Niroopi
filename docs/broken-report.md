# Niroopi contract proof report

Not proved: 1 failed, 0 errors, 3 of 3 covers reached.

| Modules | Goals | Proved | Failed | Bounded | Unknown | Obligations proved | Covers reached | Requires trusted |
|---|---|---|---|---|---|---|---|---|
| 1 | 6 | 5 | 1 | 0 | 0 | 0 / 0 | 3 / 3 | 2 |

Engines: smtbmc z3 (k-induction), abc pdr (for proofs k-induction could not close). Bounded depth: 20 cycles.

**proved** holds for every input sequence that meets the module's `requires`, from reset, with no depth limit. **bounded** means no failure within the depth, but the proof did not close. **failed** comes with a waveform. A `requires` clause is trusted, not proved: at a parent it becomes an obligation the parent must prove.

## fifo

Contract: `fifo.svc`. RTL: `fifo.svc`. Work folder: `/tmp/out_broken/fifo`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `no_write_when_full` | `full -> !wr_en` |  |
| ASSUMED | requires `no_read_when_empty` | `empty -> !rd_en` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `never_overflows` | `count <= 16` | abc pdr |
| FAILED | ensures `full_flag` | `full == (count == 16)` | bounded model check; counterexample at step 17, waveform `fifo/fifo_g1/engine_0/trace.vcd` |
| PROVED | ensures `empty_flag` | `empty == (count == 0)` | abc pdr |
| PROVED | ensures `reset_empties` | `reset => empty && !full` | k-induction, k=20 |
| PROVED | ensures `head_is_stable` | `!empty && !rd_en => rd_data == old(rd_data)` | abc pdr |
| PROVED | ensures `write_shows_up` | `empty && wr_en => !empty && rd_data == old(wr_data)` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `fills_up` | `full` | reached at step 17 |
| REACHED | cover `read_and_write` | `wr_en && rd_en && !full && !empty` | reached at step 3 |
| REACHED | cover `requires_are_satisfiable` | `8 cycles out of reset meet every requires` | reached at step 1 |

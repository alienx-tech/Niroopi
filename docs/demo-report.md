# Niroopi contract proof report

Every contract is proved: 15 of 15 goals, 2 of 2 obligations, 7 of 7 covers reached.

| Modules | Goals | Proved | Failed | Bounded | Unknown | Obligations proved | Covers reached | Requires trusted |
|---|---|---|---|---|---|---|---|---|
| 3 | 15 | 15 | 0 | 0 | 0 | 2 / 2 | 7 / 7 | 3 |

Engines: smtbmc z3 (k-induction), abc pdr (for proofs k-induction could not close). Bounded depth: 20 cycles.

**proved** holds for every input sequence that meets the module's `requires`, from reset, with no depth limit. **bounded** means no failure within the depth, but the proof did not close. **failed** comes with a waveform. A `requires` clause is trusted, not proved: at a parent it becomes an obligation the parent must prove.

## fifo

Contract: `fifo.svc`. RTL: `fifo.svc`. Work folder: `/tmp/out_demo/fifo`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `no_write_when_full` | `full -> !wr_en` |  |
| ASSUMED | requires `no_read_when_empty` | `empty -> !rd_en` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `never_overflows` | `count <= 16` | abc pdr |
| PROVED | ensures `full_flag` | `full == (count == 16)` | abc pdr |
| PROVED | ensures `empty_flag` | `empty == (count == 0)` | abc pdr |
| PROVED | ensures `reset_empties` | `reset => empty && !full` | k-induction, k=20 |
| PROVED | ensures `head_is_stable` | `!empty && !rd_en => rd_data == old(rd_data)` | abc pdr |
| PROVED | ensures `write_shows_up` | `empty && wr_en => !empty && rd_data == old(wr_data)` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `fills_up` | `full` | reached at step 18 |
| REACHED | cover `read_and_write` | `wr_en && rd_en && !full && !empty` | reached at step 3 |
| REACHED | cover `requires_are_satisfiable` | `8 cycles out of reset meet every requires` | reached at step 1 |

## mul8

Contract: `mul8.svc`. RTL: `mul8.svc`. Work folder: `/tmp/out_demo/mul8`.

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `same_as_reference` | `equiv mul8_ref` | k-induction, k=20 |
| PROVED | ensures `times_zero` | `b == 0 -> p == 0` | k-induction, k=20 |
| PROVED | ensures `times_one` | `b == 1 -> p == {8'd0, a}` | k-induction, k=20 |
| PROVED | ensures `fits` | `p <= 16'd65025` | k-induction, k=20 |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `largest` | `p == 16'd65025` | reached at step 2 |
| REACHED | cover `requires_are_satisfiable` | `8 cycles out of reset meet every requires` | reached at step 1 |

## stream_buffer

Contract: `stream_buffer.svc`. RTL: `stream_buffer.svc`. Work folder: `/tmp/out_demo/stream_buffer`.

Uses `fifo` through its contract only (assume-guarantee); that contract is fully proved.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `receiver_keeps_up` | `out_valid ~> out_ready within 4` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `never_holds_more_than_16` | `stored <= 16` | abc pdr |
| PROVED | ensures `ready_unless_full` | `in_ready == (stored != 16)` | abc pdr |
| PROVED | ensures `valid_when_holding` | `out_valid == (stored != 0)` | abc pdr |
| PROVED | ensures `data_held_while_stalled` | `out_valid && !out_ready => out_valid && out_data == old(out_data)` | k-induction, k=20 |
| PROVED | ensures `space_comes_back` | `!in_ready ~> in_ready within 5` | k-induction, k=20 |

### Obligations to child contracts

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | requires `fifo.no_read_when_empty` | `empty -> !rd_en` | k-induction, k=20 |
| PROVED | requires `fifo.no_write_when_full` | `full -> !wr_en` | k-induction, k=20 |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `becomes_full` | `!in_ready` | reached at step 21 |
| REACHED | cover `requires_are_satisfiable` | `8 cycles out of reset meet every requires` | reached at step 1 |

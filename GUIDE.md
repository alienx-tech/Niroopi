# How to use Niroopi

This guide takes you from a fresh clone to your first proof. You write a small
contract, watch it pass, break the design on purpose, and read the failure.
You need to know basic SystemVerilog. You do not need to know formal
verification.

## The idea

A **contract** says what a module promises. You write it next to the RTL in a
`.svc` file. Niroopi then checks every input sequence the contract allows,
instead of the few a testbench tries. Each promise gets its own answer, and a
broken promise comes with a waveform.

## 1. Install

You need Go 1.26 or later to build:

```sh
git clone https://github.com/alienx-tech/Niroopi.git
cd Niroopi
go build -o bin/niroopi ./cmd/niroopi
bin/niroopi check examples/demo
```

`check` needs only Go. To run proofs you also need SymbiYosys, Yosys,
yosys-abc and z3 from one matching release. Choose one of these.

**OSS CAD Suite.** Install it and put its tools on your `PATH`. Nothing else is
needed.

**Python packages, on Debian 12 or Ubuntu 24.04.** Their `yosys` package is
version 0.33, which matches the Python package below.

```sh
sudo apt-get install -y yosys python3-venv
python3 -m venv .venv
.venv/bin/pip install 'yowasp-yosys==0.33.*' z3-solver

cat > .venv/bin/sby <<'SH'
#!/bin/sh
exec yowasp-sby --yosys yowasp-yosys --smtbmc yowasp-yosys-smtbmc --abc /usr/bin/yosys-abc "$@"
SH
chmod +x .venv/bin/sby
export PATH="$PWD/.venv/bin:$PATH"
```

This version of SymbiYosys can hang after a proof runs out of time. Apply the
same fix the `Dockerfile` uses, once:

```sh
sed -i 's/^        self\.terminated = True$/&\n        if self.job_lease:\n            self.job_lease.done()\n            self.job_lease = None/' \
  .venv/lib/python3*/site-packages/yowasp_yosys/share/python3/sby_core.py
```

The small `sby` script saves you from passing the tool names every time. Run
the `export` line again in each new terminal.

## 2. Write your first contract

Make a folder named `my_counter` and save this in it as `counter.svc`. It is a
counter that stops at 9.

```systemverilog
module counter (
  input  logic       clk,
  input  logic       rst,
  input  logic       en,
  output logic [3:0] q
);
  always_ff @(posedge clk)
    if (rst) q <= 4'd0;
    else if (en && q != 4'd9) q <= q + 4'd1;
endmodule

contract counter {
  clock clk;
  reset rst;
  ensures starts_at_zero { reset => q == 0 }
  ensures never_past_9   { q <= 9 }
  ensures holds_when_off { !en => q == old(q) }
  cover   reaches_9      { q == 9 }
}
```

In plain words:

- `starts_at_zero`: in the first cycle after reset, `q` is 0.
- `never_past_9`: `q` is never more than 9.
- `holds_when_off`: if `en` was low, `q` keeps its value in the next cycle.
- `reaches_9`: show that 9 can actually happen.

## 3. Prove it

```sh
bin/niroopi check my_counter      # syntax only, instant
bin/niroopi compile my_counter    # runs the proofs
```

```
counter
  PROVED    ensures starts_at_zero (k-induction, k=20)
  PROVED    ensures never_past_9 (k-induction, k=20)
  PROVED    ensures holds_when_off (k-induction, k=20)
  REACHED   cover reaches_9
  REACHED   cover requires_are_satisfiable
```

This takes a few seconds. Larger designs can take minutes.

## 4. Break it on purpose

Remove the stop at 9:

```systemverilog
    else if (en) q <= q + 4'd1;
```

Run `compile` again:

```
  PROVED    ensures starts_at_zero (k-induction, k=20)
  FAILED    ensures never_past_9 (bounded model check) waveform counter/counter_g1/engine_0/trace.vcd
  PROVED    ensures holds_when_off (k-induction, k=20)
```

The waveform path is relative to the build folder, `my_counter/niroopi_build`.
Open it in a viewer such as GTKWave:

```sh
gtkwave my_counter/niroopi_build/counter/counter_g1/engine_0/trace.vcd
```

`report.md` in the same build folder gives the step at which it failed.

## 5. Read the result

| You see | It means | What to do |
|---|---|---|
| `PROVED` | The promise holds for every allowed input, for all time. | Check that the promise says what you meant. |
| `FAILED` | Niroopi found a way to break it. | Open the waveform. Fix the RTL, or the contract if it is wrong. |
| `BOUNDED` | No failure in the first cycles, but not proved for all time. | Raise `-depth`, or add a helper `assert` in the RTL under `` `ifdef FORMAL ``. |
| `UNKNOWN` | The tools ran out of time. | Raise `-timeout`, or make the module smaller. |
| `UNREACHED` | A cover never happened. | Raise `-cover-depth`, or look for a `requires` that is too strict. |
| `ERROR` | The tools could not run the check. | Read the reason in `report.md`. |

If `requires_are_satisfiable` is `UNREACHED`, your `requires` contradict each
other and the other results for that module mean nothing. Fix that first.

## 6. Write contracts for your own module

Work in this order:

1. **Name the clock and reset.** For an active-low reset, write
   `reset rst_n active_low;`.
2. **Start with what happens after reset.** For example,
   `ensures starts_empty { reset => empty }`.
3. **Add one promise at a time.** Prove each before you write the next.
4. **Add a `requires` only for a real rule about the inputs.** Niroopi trusts
   it, so a rule that is too strict can hide a bug.
5. **Add a `cover` for each interesting state,** such as full or done.

The forms you will use most:

| Write | To say |
|---|---|
| `{ count <= 16 }` | This is always true. |
| `{ full -> !wr_en }` | In the same cycle, if the left is true, so is the right. |
| `{ !en => q == old(q) }` | If the left was true, the right is true one cycle later. |
| `{ req ~> ack within 5 }` | After `req`, `ack` comes within 5 cycles. |

To count something the ports do not show, use a `ghost`. It exists only in the
proof, not in your hardware. See `examples/demo/fifo.svc`.

## 7. Use the built-in bus rules

If your module has an AXI or APB port, one line adds the bus rules:

```systemverilog
use axi4_stream as subordinate on s_axis_;
```

`s_axis_` is the start of your port names, as in `s_axis_tvalid`. To see what
is available:

```sh
bin/niroopi protocols
bin/niroopi protocols axi4_lite
```

These rules cover the bus only. What your module does with the data still needs
its own promises. See `examples/axi/axis_fifo.svc`.

## 8. Try the examples

| Folder | What it shows |
|---|---|
| `examples/demo` | A FIFO, a multiplier checked against a reference, and a module that uses the FIFO |
| `examples/broken` | The FIFO with one bug; `full_flag` fails |
| `examples/axi` | Five modules with AXI or APB ports |
| `examples/axi_broken` | Three of those with a bug each |

```sh
bin/niroopi compile -timeout 60s examples/broken
```

This took about 5 minutes on a 2-core machine.

## Know the limits

Read these before you rely on a result:

- **One clock per module.** Asynchronous resets are treated as synchronous.
- **Parameters are not supported.** A contract covers one set of sizes. If the
  header uses `[W-1:0]`, you must list the ports in the contract yourself.
  `compile` reports an `ERROR` if a width does not match the RTL.
- **Keep your simulations.** A proof covers only what the contract says.

The full list is in [`docs/design.md`](docs/design.md).

## Get help

Open an [issue](https://github.com/alienx-tech/Niroopi/issues) with the command
you ran, a small example you can share, and the output. All flags and the full
contract syntax are in the [README](README.md).

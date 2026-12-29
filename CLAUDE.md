# Niroopi

SystemVerilog superset with per-module contracts, proved with SymbiYosys.
Go 1.26, standard library only.

## Commands

- Build: `go build -o bin/niroopi ./cmd/niroopi`
- Fast tests (fake sby): `go test ./...`
- Real proofs (slow): `go test -tags formal ./internal/project/` (see README Setup)
- Before finishing: `gofmt -l .` prints nothing, `go vet ./...` passes.

## Layout

- `internal/contract`: lexer, parser, checks, `.svc` split, ANSI header ports, lowering of bodies to SV expressions.
- `internal/contract/protocol.go` and `stdlib/axi.svc`: interface contracts (`protocol` blocks, `use ... as <role> on <prefix>`), built-in AXI4 (bursts), AXI4-Lite, AXI4-Stream and APB (stdlib/axi.svc, axi4.svc, apb.svc).
- `internal/gen`: checker, top, stub and `.sby` generation; line-to-clause labels.
- `internal/prove`: runs sby and parses its logs.
- `internal/project`: loads a folder, orders modules children first, compiles and maps results.
- `internal/report`: statuses, counts, verdict, report.md/report.json.
- `cmd/niroopi`: CLI.
- `examples/demo` and `examples/axi` must prove fully; `examples/broken` must fail `full_flag`; `examples/axi_broken` must fail `s_axil_b_only_after_write` (axil_regs), `s_axi_rlast_on_last_beat` (axi_ram) and `m_apb_access_held_until_ready` (axil_to_apb).

## Rules that must hold

- Plain `.sv` input passes through unchanged; split keeps line numbers.
- One sby task per goal; a goal never assumes another goal of the same module.
- A parent uses a child's stub only with the child's requires as obligations.
- In the cycle that first breaks a child's requires, its stub assumes only goals proved for that cycle (`SVC_PAST_ONLY`, `_steady.sby`); after it, nothing.
- Never report PROVED unless the tool said PASS. BOUNDED is not PROVED.
- RTL may not contain assume/restrict/any*/all*.
- A protocol rule promised by the module's own role is an ensures; by the other role, a requires. Never both.
- Exit codes: 0 all proved, 1 failed/unreached/error, 2 partly proved, 3 input or setup.

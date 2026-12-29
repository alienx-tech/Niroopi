# Niroopi contract proof report

Every contract is proved: 50 of 50 goals, 0 of 0 obligations, 20 of 20 covers reached.

| Modules | Goals | Proved | Failed | Bounded | Unknown | Obligations proved | Covers reached | Requires trusted |
|---|---|---|---|---|---|---|---|---|
| 5 | 50 | 50 | 0 | 0 | 0 | 0 / 0 | 20 / 20 | 39 |

Engines: smtbmc z3 (k-induction), abc pdr (for proofs k-induction could not close). Bounded depth: 10 cycles.

**proved** holds for every input sequence that meets the module's `requires`, from reset, with no depth limit. **bounded** means no failure within the depth, but the proof did not close. **failed** comes with a waveform. A `requires` clause is trusted, not proved: at a parent it becomes an obligation the parent must prove.

## apb_timer

Contract: `apb_timer.svc`. RTL: `apb_timer.svc`. Work folder: `/tmp/out_axi2/apb_timer`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `s_apb_psel_low_after_reset` (from apb as subordinate on s_apb_) | `reset => ! s_apb_psel` |  |
| ASSUMED | requires `s_apb_penable_low_after_reset` (from apb as subordinate on s_apb_) | `reset => ! s_apb_penable` |  |
| ASSUMED | requires `s_apb_enable_only_when_selected` (from apb as subordinate on s_apb_) | `s_apb_penable -> s_apb_psel` |  |
| ASSUMED | requires `s_apb_access_follows_setup` (from apb as subordinate on s_apb_) | `s_apb_psel && ! s_apb_penable => s_apb_psel && s_apb_penable` |  |
| ASSUMED | requires `s_apb_access_held_until_ready` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_penable && ! s_apb_pready => s_apb_psel && s_apb_penable` |  |
| ASSUMED | requires `s_apb_enable_drops_after_transfer` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_penable && s_apb_pready => ! s_apb_penable` |  |
| ASSUMED | requires `s_apb_request_held` (from apb as subordinate on s_apb_) | `s_apb_psel && ! ( s_apb_penable && s_apb_pready ) => s_apb_paddr == old ( s_apb_paddr ) && s_apb_pwrite == old ( s_apb_pwrite )` |  |
| ASSUMED | requires `s_apb_wdata_held` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_pwrite && ! ( s_apb_penable && s_apb_pready ) => s_apb_pwdata == old ( s_apb_pwdata )` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `one_wait_state` | `s_apb_psel && s_apb_penable && !old(s_apb_penable) -> !s_apb_pready` | k-induction, k=10 |
| PROVED | ensures `answers_after_wait` | `s_apb_psel && s_apb_penable && old(s_apb_psel && s_apb_penable && !s_apb_pready) -> s_apb_pready` | k-induction, k=10 |
| PROVED | ensures `error_only_on_bad_address` | `s_apb_pslverr -> s_apb_psel && s_apb_penable && s_apb_pready && s_apb_paddr[3:2] == 2'd3` | k-induction, k=10 |
| PROVED | ensures `load_reads_back` | `s_apb_psel && s_apb_penable && s_apb_pready && !s_apb_pwrite && s_apb_paddr[3:2] == 2'd1 -> s_apb_prdata == last_load` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `s_apb_write_done` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_penable && s_apb_pready && s_apb_pwrite` | reached at step 4 |
| REACHED | cover `s_apb_read_done` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_penable && s_apb_pready && ! s_apb_pwrite` | reached at step 4 |
| REACHED | cover `s_apb_wait_state` (from apb as subordinate on s_apb_) | `s_apb_psel && s_apb_penable && ! s_apb_pready` | reached at step 3 |
| REACHED | cover `requires_are_satisfiable` | `5 cycles out of reset meet every requires` | reached at step 1 |

## axi_ram

Contract: `axi_ram.svc`. RTL: `axi_ram.svc`. Work folder: `/tmp/out_axi2/axi_ram`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `s_axi_awvalid_low_after_reset` (from axi4 as subordinate on s_axi_) | `reset => ! s_axi_awvalid` |  |
| ASSUMED | requires `s_axi_wvalid_low_after_reset` (from axi4 as subordinate on s_axi_) | `reset => ! s_axi_wvalid` |  |
| ASSUMED | requires `s_axi_arvalid_low_after_reset` (from axi4 as subordinate on s_axi_) | `reset => ! s_axi_arvalid` |  |
| ASSUMED | requires `s_axi_aw_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_awvalid && ! s_axi_awready => s_axi_awvalid && s_axi_awaddr == old ( s_axi_awaddr ) && s_axi_awlen == old ( s_axi_awlen ) && s_axi_awsize == old ( s_axi_awsize ) && s_axi_awburst == old ( s_axi_awburst )` |  |
| ASSUMED | requires `s_axi_awid_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_awvalid && ! s_axi_awready => s_axi_awid == old ( s_axi_awid )` |  |
| ASSUMED | requires `s_axi_w_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_wvalid && ! s_axi_wready => s_axi_wvalid && s_axi_wdata == old ( s_axi_wdata ) && s_axi_wlast == old ( s_axi_wlast )` |  |
| ASSUMED | requires `s_axi_wstrb_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_wvalid && ! s_axi_wready => s_axi_wstrb == old ( s_axi_wstrb )` |  |
| ASSUMED | requires `s_axi_ar_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_arvalid && ! s_axi_arready => s_axi_arvalid && s_axi_araddr == old ( s_axi_araddr ) && s_axi_arlen == old ( s_axi_arlen ) && s_axi_arsize == old ( s_axi_arsize ) && s_axi_arburst == old ( s_axi_arburst )` |  |
| ASSUMED | requires `s_axi_arid_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_arvalid && ! s_axi_arready => s_axi_arid == old ( s_axi_arid )` |  |
| ASSUMED | requires `s_axi_aw_burst_type_legal` (from axi4 as subordinate on s_axi_) | `s_axi_awvalid -> s_axi_awburst != 2'b11` |  |
| ASSUMED | requires `s_axi_ar_burst_type_legal` (from axi4 as subordinate on s_axi_) | `s_axi_arvalid -> s_axi_arburst != 2'b11` |  |
| ASSUMED | requires `s_axi_aw_wrap_length_legal` (from axi4 as subordinate on s_axi_) | `s_axi_awvalid && s_axi_awburst == 2'b10 -> s_axi_awlen == 1 \|\| s_axi_awlen == 3 \|\| s_axi_awlen == 7 \|\| s_axi_awlen == 15` |  |
| ASSUMED | requires `s_axi_ar_wrap_length_legal` (from axi4 as subordinate on s_axi_) | `s_axi_arvalid && s_axi_arburst == 2'b10 -> s_axi_arlen == 1 \|\| s_axi_arlen == 3 \|\| s_axi_arlen == 7 \|\| s_axi_arlen == 15` |  |
| ASSUMED | requires `s_axi_wlast_on_last_beat` (from axi4 as subordinate on s_axi_) | `s_axi_wvalid && s_axi_aw_wait == 1 -> s_axi_wlast == ( s_axi_w_beat == s_axi_aw_len )` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `always_okay` | `s_axi_bresp == 2'b00 && s_axi_rresp == 2'b00` | k-induction, k=10 |
| PROVED | ensures `one_write_at_a_time` | `s_axi_aw_open <= 1` | abc pdr |
| PROVED | ensures `one_read_at_a_time` | `s_axi_ar_open <= 1` | abc pdr |
| PROVED | ensures `answers_with_its_id` | `s_axi_bvalid -> s_axi_bid == write_id` | abc pdr |
| PROVED | ensures `s_axi_bvalid_low_after_reset` (from axi4 as subordinate on s_axi_) | `reset => ! s_axi_bvalid` | k-induction, k=10 |
| PROVED | ensures `s_axi_rvalid_low_after_reset` (from axi4 as subordinate on s_axi_) | `reset => ! s_axi_rvalid` | k-induction, k=10 |
| PROVED | ensures `s_axi_b_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_bvalid && ! s_axi_bready => s_axi_bvalid && s_axi_bresp == old ( s_axi_bresp )` | k-induction, k=10 |
| PROVED | ensures `s_axi_bid_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_bvalid && ! s_axi_bready => s_axi_bid == old ( s_axi_bid )` | abc pdr |
| PROVED | ensures `s_axi_r_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_rvalid && ! s_axi_rready => s_axi_rvalid && s_axi_rdata == old ( s_axi_rdata ) && s_axi_rresp == old ( s_axi_rresp ) && s_axi_rlast == old ( s_axi_rlast )` | abc pdr |
| PROVED | ensures `s_axi_rid_held_until_ready` (from axi4 as subordinate on s_axi_) | `s_axi_rvalid && ! s_axi_rready => s_axi_rid == old ( s_axi_rid )` | k-induction, k=10 |
| PROVED | ensures `s_axi_b_only_after_write` (from axi4 as subordinate on s_axi_) | `s_axi_bvalid -> s_axi_aw_open != 0 && s_axi_w_done != 0` | abc pdr |
| PROVED | ensures `s_axi_r_only_after_read` (from axi4 as subordinate on s_axi_) | `s_axi_rvalid -> s_axi_ar_open != 0` | abc pdr |
| PROVED | ensures `s_axi_rlast_on_last_beat` (from axi4 as subordinate on s_axi_) | `s_axi_rvalid && s_axi_ar_open == 1 -> s_axi_rlast == ( s_axi_r_beat == s_axi_ar_len )` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `s_axi_write_burst_done` (from axi4 as subordinate on s_axi_) | `s_axi_bvalid && s_axi_bready && s_axi_aw_len != 0` | reached at step 6 |
| REACHED | cover `s_axi_read_burst_done` (from axi4 as subordinate on s_axi_) | `s_axi_rvalid && s_axi_rready && s_axi_rlast && s_axi_ar_len != 0` | reached at step 5 |
| REACHED | cover `requires_are_satisfiable` | `5 cycles out of reset meet every requires` | reached at step 1 |

## axil_regs

Contract: `axil_regs.svc`. RTL: `axil_regs.svc`. Work folder: `/tmp/out_axi2/axil_regs`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `s_axil_awvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_awvalid` |  |
| ASSUMED | requires `s_axil_wvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_wvalid` |  |
| ASSUMED | requires `s_axil_arvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_arvalid` |  |
| ASSUMED | requires `s_axil_aw_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_awvalid && ! s_axil_awready => s_axil_awvalid && s_axil_awaddr == old ( s_axil_awaddr )` |  |
| ASSUMED | requires `s_axil_w_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_wvalid && ! s_axil_wready => s_axil_wvalid && s_axil_wdata == old ( s_axil_wdata )` |  |
| ASSUMED | requires `s_axil_wstrb_held` (from axi4_lite as subordinate on s_axil_) | `s_axil_wvalid && ! s_axil_wready => s_axil_wstrb == old ( s_axil_wstrb )` |  |
| ASSUMED | requires `s_axil_ar_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_arvalid && ! s_axil_arready => s_axil_arvalid && s_axil_araddr == old ( s_axil_araddr )` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `always_okay` | `s_axil_bresp == 2'b00 && s_axil_rresp == 2'b00` | k-induction, k=10 |
| PROVED | ensures `one_write_at_a_time` | `s_axil_aw_open <= 1 && s_axil_w_open <= 1` | abc pdr |
| PROVED | ensures `one_read_at_a_time` | `s_axil_ar_open <= 1` | abc pdr |
| PROVED | ensures `s_axil_bvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_bvalid` | k-induction, k=10 |
| PROVED | ensures `s_axil_rvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_rvalid` | k-induction, k=10 |
| PROVED | ensures `s_axil_b_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid && ! s_axil_bready => s_axil_bvalid && s_axil_bresp == old ( s_axil_bresp )` | k-induction, k=10 |
| PROVED | ensures `s_axil_r_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid && ! s_axil_rready => s_axil_rvalid && s_axil_rdata == old ( s_axil_rdata ) && s_axil_rresp == old ( s_axil_rresp )` | k-induction, k=10 |
| PROVED | ensures `s_axil_b_only_after_write` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid -> s_axil_aw_open != 0 && s_axil_w_open != 0` | abc pdr |
| PROVED | ensures `s_axil_r_only_after_read` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid -> s_axil_ar_open != 0` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `s_axil_write_done` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid && s_axil_bready` | reached at step 5 |
| REACHED | cover `s_axil_read_done` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid && s_axil_rready` | reached at step 4 |
| REACHED | cover `requires_are_satisfiable` | `5 cycles out of reset meet every requires` | reached at step 1 |

## axil_to_apb

Contract: `axil_to_apb.svc`. RTL: `axil_to_apb.svc`. Work folder: `/tmp/out_axi2/axil_to_apb`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `s_axil_awvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_awvalid` |  |
| ASSUMED | requires `s_axil_wvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_wvalid` |  |
| ASSUMED | requires `s_axil_arvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_arvalid` |  |
| ASSUMED | requires `s_axil_aw_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_awvalid && ! s_axil_awready => s_axil_awvalid && s_axil_awaddr == old ( s_axil_awaddr )` |  |
| ASSUMED | requires `s_axil_w_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_wvalid && ! s_axil_wready => s_axil_wvalid && s_axil_wdata == old ( s_axil_wdata )` |  |
| ASSUMED | requires `s_axil_ar_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_arvalid && ! s_axil_arready => s_axil_arvalid && s_axil_araddr == old ( s_axil_araddr )` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `one_request_at_a_time` | `s_axil_aw_open + s_axil_ar_open <= 1` | abc pdr |
| PROVED | ensures `apb_only_for_a_request` | `m_apb_psel -> s_axil_aw_open + s_axil_ar_open == 1` | abc pdr |
| PROVED | ensures `s_axil_bvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_bvalid` | k-induction, k=10 |
| PROVED | ensures `s_axil_rvalid_low_after_reset` (from axi4_lite as subordinate on s_axil_) | `reset => ! s_axil_rvalid` | k-induction, k=10 |
| PROVED | ensures `s_axil_b_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid && ! s_axil_bready => s_axil_bvalid && s_axil_bresp == old ( s_axil_bresp )` | abc pdr |
| PROVED | ensures `s_axil_r_held_until_ready` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid && ! s_axil_rready => s_axil_rvalid && s_axil_rdata == old ( s_axil_rdata ) && s_axil_rresp == old ( s_axil_rresp )` | abc pdr |
| PROVED | ensures `s_axil_b_only_after_write` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid -> s_axil_aw_open != 0 && s_axil_w_open != 0` | abc pdr |
| PROVED | ensures `s_axil_r_only_after_read` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid -> s_axil_ar_open != 0` | abc pdr |
| PROVED | ensures `m_apb_psel_low_after_reset` (from apb as manager on m_apb_) | `reset => ! m_apb_psel` | k-induction, k=10 |
| PROVED | ensures `m_apb_penable_low_after_reset` (from apb as manager on m_apb_) | `reset => ! m_apb_penable` | k-induction, k=10 |
| PROVED | ensures `m_apb_enable_only_when_selected` (from apb as manager on m_apb_) | `m_apb_penable -> m_apb_psel` | k-induction, k=10 |
| PROVED | ensures `m_apb_access_follows_setup` (from apb as manager on m_apb_) | `m_apb_psel && ! m_apb_penable => m_apb_psel && m_apb_penable` | k-induction, k=10 |
| PROVED | ensures `m_apb_access_held_until_ready` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_penable && ! m_apb_pready => m_apb_psel && m_apb_penable` | k-induction, k=10 |
| PROVED | ensures `m_apb_enable_drops_after_transfer` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_penable && m_apb_pready => ! m_apb_penable` | k-induction, k=10 |
| PROVED | ensures `m_apb_request_held` (from apb as manager on m_apb_) | `m_apb_psel && ! ( m_apb_penable && m_apb_pready ) => m_apb_paddr == old ( m_apb_paddr ) && m_apb_pwrite == old ( m_apb_pwrite )` | k-induction, k=10 |
| PROVED | ensures `m_apb_wdata_held` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_pwrite && ! ( m_apb_penable && m_apb_pready ) => m_apb_pwdata == old ( m_apb_pwdata )` | k-induction, k=10 |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `s_axil_write_done` (from axi4_lite as subordinate on s_axil_) | `s_axil_bvalid && s_axil_bready` | reached at step 6 |
| REACHED | cover `s_axil_read_done` (from axi4_lite as subordinate on s_axil_) | `s_axil_rvalid && s_axil_rready` | reached at step 6 |
| REACHED | cover `m_apb_write_done` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_penable && m_apb_pready && m_apb_pwrite` | reached at step 5 |
| REACHED | cover `m_apb_read_done` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_penable && m_apb_pready && ! m_apb_pwrite` | reached at step 5 |
| REACHED | cover `m_apb_wait_state` (from apb as manager on m_apb_) | `m_apb_psel && m_apb_penable && ! m_apb_pready` | reached at step 5 |
| REACHED | cover `requires_are_satisfiable` | `5 cycles out of reset meet every requires` | reached at step 1 |

## axis_fifo

Contract: `axis_fifo.svc`. RTL: `axis_fifo.svc`. Work folder: `/tmp/out_axi2/axis_fifo`.

### Requires (trusted)

| Status | Clause | Contract | Result |
|---|---|---|---|
| ASSUMED | requires `s_axis_valid_low_after_reset` (from axi4_stream as subordinate on s_axis_) | `reset => ! s_axis_tvalid` |  |
| ASSUMED | requires `s_axis_valid_held_until_ready` (from axi4_stream as subordinate on s_axis_) | `s_axis_tvalid && ! s_axis_tready => s_axis_tvalid` |  |
| ASSUMED | requires `s_axis_data_held_until_ready` (from axi4_stream as subordinate on s_axis_) | `s_axis_tvalid && ! s_axis_tready => s_axis_tdata == old ( s_axis_tdata )` |  |
| ASSUMED | requires `s_axis_last_held_until_ready` (from axi4_stream as subordinate on s_axis_) | `s_axis_tvalid && ! s_axis_tready => s_axis_tlast == old ( s_axis_tlast )` |  |

### Goals

| Status | Clause | Contract | Result |
|---|---|---|---|
| PROVED | ensures `holds_at_most_four` | `held <= 4` | abc pdr |
| PROVED | ensures `ready_unless_full` | `s_axis_tready == (held != 4)` | abc pdr |
| PROVED | ensures `valid_when_holding` | `m_axis_tvalid == (held != 0)` | abc pdr |
| PROVED | ensures `passes_straight_through` | `held == 0 && s_axis_tvalid => m_axis_tvalid && m_axis_tdata == old(s_axis_tdata) && m_axis_tlast == old(s_axis_tlast)` | abc pdr |
| PROVED | ensures `m_axis_valid_low_after_reset` (from axi4_stream as manager on m_axis_) | `reset => ! m_axis_tvalid` | k-induction, k=10 |
| PROVED | ensures `m_axis_valid_held_until_ready` (from axi4_stream as manager on m_axis_) | `m_axis_tvalid && ! m_axis_tready => m_axis_tvalid` | abc pdr |
| PROVED | ensures `m_axis_data_held_until_ready` (from axi4_stream as manager on m_axis_) | `m_axis_tvalid && ! m_axis_tready => m_axis_tdata == old ( m_axis_tdata )` | abc pdr |
| PROVED | ensures `m_axis_last_held_until_ready` (from axi4_stream as manager on m_axis_) | `m_axis_tvalid && ! m_axis_tready => m_axis_tlast == old ( m_axis_tlast )` | abc pdr |

### Covers

| Status | Clause | Contract | Result |
|---|---|---|---|
| REACHED | cover `fills_up` | `!s_axis_tready` | reached at step 7 |
| REACHED | cover `s_axis_transfer` (from axi4_stream as subordinate on s_axis_) | `s_axis_tvalid && s_axis_tready` | reached at step 3 |
| REACHED | cover `m_axis_transfer` (from axi4_stream as manager on m_axis_) | `m_axis_tvalid && m_axis_tready` | reached at step 4 |
| REACHED | cover `requires_are_satisfiable` | `5 cycles out of reset meet every requires` | reached at step 1 |

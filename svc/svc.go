// Package svc is svcontract as a library, for programs that drive it
// themselves, such as an RTL agent. It adds no behaviour of its own: it gives
// other modules the loading, compiling and reporting that the svcontract
// command uses.
package svc

import (
	"svcontract/internal/contract"
	"svcontract/internal/project"
	"svcontract/internal/prove"
	"svcontract/internal/report"
)

type (
	// Project is a loaded folder of .sv and .svc files.
	Project = project.Project
	// Options say how to compile: build folder, depth, solver, runner.
	Options = project.Options
	// Runner runs SymbiYosys; set Exec to run it somewhere else.
	Runner = prove.Runner
	// Result is a compile's outcome: per module, every clause with its status.
	Result = report.Result
	// Module is one module's results.
	Module = report.Module
	// Clause is one requires, ensures, invariant or cover, with its status.
	Clause = report.Clause
	// Status says what the tools found for a clause.
	Status = report.Status
	// Contract is a parsed contract block.
	Contract = contract.Contract
)

// The statuses a clause can have.
const (
	Proved    = report.Proved
	Failed    = report.Failed
	Bounded   = report.Bounded
	Unknown   = report.Unknown
	Error     = report.Error
	Reached   = report.Reached
	Unreached = report.Unreached
	Assumed   = report.Assumed
	NotRun    = report.NotRun
)

// ErrSetup means SymbiYosys could not run at all.
var ErrSetup = prove.ErrSetup

// Load reads a folder of .sv and .svc files and checks every contract in it.
func Load(dir string) (*Project, error) { return project.Load(dir) }

// Compile lowers every contract and, with Options.Run, proves it, children
// first. It also writes report.md and report.json into Options.Out.
func Compile(p *Project, o Options) (*Result, error) { return project.Compile(p, o) }

// Library lists the built-in interface contracts (AXI4, AXI4-Lite,
// AXI4-Stream, APB) by name.
func Library() []string { return contract.LibraryNames() }

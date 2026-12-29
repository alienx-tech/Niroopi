// Package contract reads module contracts, the one addition this project makes
// to SystemVerilog. A contract says what a module may assume about its inputs
// (requires) and what it promises about its outputs (ensures, invariant), in the
// requires/ensures style of Anthropic's Rattle, adapted to clocked hardware.
package contract

// Dir is a port direction.
type Dir int

const (
	In Dir = iota
	Out
)

func (d Dir) String() string {
	if d == In {
		return "input"
	}
	return "output"
}

// Port is one module port. Width is MSB-LSB+1.
type Port struct {
	Name     string
	Dir      Dir
	MSB, LSB int
	Line     int
	// Unsized is the range as written when it is not two numbers, such as
	// [W-1:0]. Only HeaderOutline sets it; MSB and LSB then mean nothing.
	Unsized string
}

// Width is the number of bits.
func (p Port) Width() int {
	if p.MSB >= p.LSB {
		return p.MSB - p.LSB + 1
	}
	return p.LSB - p.MSB + 1
}

// Range is the SystemVerilog range, or "" for one bit.
func (p Port) Range() string { return rangeText(p.MSB, p.LSB) }

func rangeText(msb, lsb int) string {
	if msb == 0 && lsb == 0 {
		return ""
	}
	return "[" + itoa(msb) + ":" + itoa(lsb) + "]"
}

// Ghost is state that exists only in the proof, computed from the ports.
type Ghost struct {
	Name        string
	MSB, LSB    int
	Reset, Next string // lowered SystemVerilog expressions
	Line        int
}

// Range is the SystemVerilog range, or "" for one bit.
func (g Ghost) Range() string { return rangeText(g.MSB, g.LSB) }

// Reference names a simple model module with the same ports, used for
// equivalence (typically for arithmetic).
type Reference struct {
	Module string
	File   string // relative to the contract's file
	Line   int
}

// Kind is the clause keyword.
type Kind int

const (
	Requires  Kind = iota // what the module assumes about its inputs
	Ensures               // what it promises about its outputs
	Invariant             // a fact about ghost state that always holds
	Cover                 // a behaviour that must be reachable
)

func (k Kind) String() string {
	return [...]string{"requires", "ensures", "invariant", "cover"}[k]
}

// Form is the shape of a clause body.
type Form int

const (
	Always     Form = iota // P: holds in every cycle out of reset
	Implies                // A -> B: in the same cycle
	Next                   // A => B: B in the cycle after A
	AfterReset             // reset => B: B in the first cycle after reset
	Within                 // A ~> B within N: B within N cycles of A
	Equiv                  // equiv ref [on a, b]: outputs equal the reference model's
)

// Clause is one named goal or assumption.
type Clause struct {
	Kind   Kind
	Name   string
	Form   Form
	Source string // the body as written in the contract
	Ante   string // lowered antecedent (Implies, Next, Within)
	Cons   string // lowered consequent, or the whole body for Always
	N      int    // Within bound
	Ref    string // Equiv reference module
	On     []string
	Line   int
	From   string // the protocol use it came from, such as "axi4_lite as subordinate on s_axil_"
}

// Contract is one module's contract.
type Contract struct {
	Module   string
	File     string // where it was written
	Line     int
	Clock    string // "" means none: checks use the formal global clock
	Reset    string // "" means none
	ResetLow bool
	Ports    []Port
	Ghosts   []Ghost
	Refs     []Reference
	Clauses  []Clause
	Uses     []Use

	parser    *parser
	protocols map[string]*Protocol // set until Bind has checked the contract
}

// Port returns the named port.
func (c *Contract) Port(name string) (Port, bool) {
	for _, p := range c.Ports {
		if p.Name == name {
			return p, true
		}
	}
	return Port{}, false
}

// Ref returns the named reference.
func (c *Contract) Ref(name string) (Reference, bool) {
	for _, r := range c.Refs {
		if r.Module == name {
			return r, true
		}
	}
	return Reference{}, false
}

// Goals are the clauses a module must prove: ensures and invariants.
func (c *Contract) Goals() []Clause { return c.filter(Ensures, Invariant) }

// Assumptions are the requires clauses.
func (c *Contract) Assumptions() []Clause { return c.filter(Requires) }

// Covers are the cover clauses.
func (c *Contract) Covers() []Clause { return c.filter(Cover) }

func (c *Contract) filter(kinds ...Kind) []Clause {
	var out []Clause
	for _, cl := range c.Clauses {
		for _, k := range kinds {
			if cl.Kind == k {
				out = append(out, cl)
			}
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

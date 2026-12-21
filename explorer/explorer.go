// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package explorer implements safe, read-only, access to hardware registers
// described by a register database, it is the core of the peek web
// interface.
//
// Platforms (CPU architectures) and SoCs register themselves through
// Register and RegisterSoC, see the parent package for the build tag based
// selection.
//
// Safety rules enforced before every hardware access:
//
//   - only registers present in the database are ever read and no register
//     is ever written;
//   - registers whose read has side effects (FIFO pops, interrupt
//     acknowledge, auto-increment ports, read-to-clear, status clearing,
//     index/data pairs requiring a write) are declared as skipped and are
//     never accessed;
//   - peripheral preconditions are evaluated first (clock gates, APIC mode,
//     device probes), as accessing an inactive block can fault;
//   - registers which exist only with certain features are gated on their
//     capability (SoC model, CPUID feature flags, ID registers), as reading
//     a missing register raises an exception (#GP, UNDEFINED, illegal
//     instruction);
//   - on emulated targets blocks not modeled by the emulator are skipped.
package explorer

import (
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"

	"github.com/usbarmory/peek/internal/database"
)

// Hex is a register value, JSON encoded as an hexadecimal string to
// preserve 64-bit precision in browsers.
type Hex uint64

func (h Hex) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf(`"0x%x"`, uint64(h))), nil
}

// Explorer provides safe access to a platform register database.
type Explorer struct {
	sync.Mutex

	plat    *Platform
	soc     *SoC
	bus     Bus
	periphs []*database.Peripheral
	byName  map[string]*database.Peripheral

	// detected hardware information, set by Platform.Detect
	Model     string
	Family    string
	Revision  string
	Native    bool
	Ambiguous bool
	Info      []string

	// State holds platform private state.
	State any
}

// Snapshot represents the values read from a peripheral at a given time.
type Snapshot struct {
	Name       string            `json:"name"`
	Accessible bool              `json:"accessible"`
	Reason     string            `json:"reason,omitempty"`
	Values     map[string]Hex    `json:"values"`
	Missing    map[string]string `json:"missing,omitempty"`
	CPU        string            `json:"cpu,omitempty"`
	Time       int64             `json:"time"`
	Duration   int64             `json:"duration_ns"`
}

// New returns an explorer for the default platform of the running
// architecture, a nil bus selects the default one (bare metal under
// GOOS=tamago, a simulation otherwise).
func New(bus Bus) (*Explorer, error) {
	p := defaultPlatform()

	if p == nil {
		return nil, fmt.Errorf("no default platform, available: %v", Platforms())
	}

	return NewPlatform(p.Name, bus)
}

// NewPlatform returns an explorer for the named platform, the SoC is the one
// selected by build tags (or reported by a simulated bus).
func NewPlatform(name string, bus Bus) (*Explorer, error) {
	return NewWith(name, "", bus)
}

// socNamer is implemented by buses which know the SoC they represent (e.g.
// simulations).
type socNamer interface {
	SoC() string
}

// NewWith returns an explorer for the named platform and SoC, an empty SoC
// name selects the one compiled in for the platform (if any), "none"
// restricts the explorer to CPU architecture registers.
func NewWith(platform string, soc string, bus Bus) (*Explorer, error) {
	plat, ok := platforms[platform]

	if !ok {
		return nil, fmt.Errorf("unknown platform %q, available: %v", platform, Platforms())
	}

	if bus == nil {
		bus = plat.Bus
	}

	if bus == nil {
		return nil, fmt.Errorf("no hardware bus for platform %s on this target, use a simulated bus (see package sim)", platform)
	}

	if n, ok := bus.(socNamer); ok && soc == "" {
		soc = n.SoC()
	}

	if soc == "" {
		if names := SoCs(platform); len(names) == 1 {
			soc = names[0]
		}
	}

	e := &Explorer{
		plat:   plat,
		bus:    bus,
		byName: make(map[string]*database.Peripheral),
		Native: true,
	}

	dbs := []fs.FS{database.Common, plat.DB}

	if soc != "" && soc != "none" {
		if e.soc, ok = socs[soc]; !ok || e.soc.Arch != platform {
			return nil, fmt.Errorf("SoC %q not available for %s, available: %v", soc, platform, SoCs(platform))
		}

		dbs = append(dbs, e.soc.DB...)
	}

	periphs, err := database.Load(dbs...)

	if err != nil {
		return nil, err
	}

	e.periphs = periphs

	for _, p := range periphs {
		e.byName[p.Name] = p
	}

	if plat.Detect != nil {
		plat.Detect(e)
	}

	if e.soc != nil && e.soc.Detect != nil {
		e.soc.Detect(e)
	}

	e.selectVariants()

	return e, nil
}

// selectVariants resolves peripherals declared once per family (same name,
// disjoint fam=), keeping the variant matching the detected family, or the
// first one when none matches (reported as not present).
func (e *Explorer) selectVariants() {
	var periphs []*database.Peripheral

	byName := make(map[string]*database.Peripheral)

	for _, p := range e.periphs {
		prev, dup := byName[p.Name]

		switch {
		case !dup:
			byName[p.Name] = p
			periphs = append(periphs, p)
		case !e.present(prev.Fam) && e.present(p.Fam):
			byName[p.Name] = p

			for i := range periphs {
				if periphs[i] == prev {
					periphs[i] = p
				}
			}
		}
	}

	e.periphs = periphs
	e.byName = byName
}

// SoC returns the explorer SoC (nil if only CPU registers are explored).
func (e *Explorer) SoC() *SoC {
	return e.soc
}

// Title returns a human readable target name.
func (e *Explorer) Title() string {
	if e.soc != nil {
		return e.soc.Title
	}

	return e.plat.Title
}

// Platform returns the explorer platform.
func (e *Explorer) Platform() *Platform {
	return e.plat
}

// Bus returns the explorer bus.
func (e *Explorer) Bus() Bus {
	return e.bus
}

// Peripherals returns the register database.
func (e *Explorer) Peripherals() []*database.Peripheral {
	return e.periphs
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}

	return false
}

// present reports whether a module, restricted to the given families, is
// available on the detected hardware.
func (e *Explorer) present(fam []string) bool {
	if len(fam) == 0 {
		return true
	}

	if e.Ambiguous {
		// ULL vs ULZ unknown: only allow modules present on both
		return contains(fam, "ULL") && contains(fam, "ULZ")
	}

	return contains(fam, e.Family)
}

// needs evaluates capability tokens, it returns the first unmet one.
func (e *Explorer) needs(tokens []string) (string, bool) {
	for _, t := range tokens {
		ok := false

		// a|b means either capability
		for _, alt := range strings.Split(t, "|") {
			if e.plat.Need != nil && e.plat.Need(e, alt) {
				ok = true
				break
			}
		}

		if !ok {
			return t, false
		}
	}

	return "", true
}

func (e *Explorer) cond(c database.Cond) bool {
	var v uint64

	switch c.Space {
	case database.SpaceMSR:
		v = e.bus.ReadMSR(uint32(c.Addr))
	case database.SpaceCP:
		val, ok := e.bus.ReadCPU(c.Name)
		if !ok {
			return false
		}
		v = val
	default:
		v = e.bus.ReadMMIO(c.Addr, 32)
	}

	v &= c.Mask

	switch {
	case c.Probe:
		return v != 0 && v != c.Mask
	case c.NonZero:
		return v != 0
	default:
		return v == c.Value
	}
}

// access returns whether a peripheral can be safely accessed now, conditions
// are evaluated at each call as drivers might change them at runtime.
func (e *Explorer) access(p *database.Peripheral) (ok bool, reason string) {
	if !e.present(p.Fam) {
		return false, fmt.Sprintf("not available on %s", e.Model)
	}

	if p.NoEmu && !e.Native && !e.bus.Simulated() {
		return false, "not modeled by the emulator (access would fault)"
	}

	if e.plat.Allow != nil {
		if ok, reason = e.plat.Allow(e, p); !ok {
			return
		}
	}

	if e.soc != nil && e.soc.Allow != nil {
		if ok, reason = e.soc.Allow(e, p); !ok {
			return
		}
	}

	if t, ok := e.needs(p.Need); !ok {
		return false, "missing capability: " + t
	}

	for _, c := range p.Conds {
		if !e.cond(c) {
			return false, "precondition not met: " + c.Desc
		}
	}

	return true, ""
}

func (e *Explorer) readReg(r *database.Register) (val uint64, ok bool, reason string) {
	if r.Skip != "" {
		return 0, false, r.Skip
	}

	if !e.present(r.Fam) {
		return 0, false, "not available on " + e.Model
	}

	if t, ok := e.needs(r.Need); !ok {
		return 0, false, "missing capability: " + t
	}

	switch r.Space {
	case database.SpaceCP:
		val, ok = e.bus.ReadCPU(r.Name)
		if !ok {
			return 0, false, "not readable"
		}
	case database.SpaceCPUID:
		var out [4]uint32
		out[0], out[1], out[2], out[3] = e.bus.CPUID(uint32(r.Addr), r.Sub)
		val = uint64(out[r.Out])
	case database.SpaceMSR:
		val = e.bus.ReadMSR(uint32(r.Addr))
	case database.SpaceIO:
		val = e.bus.ReadIO(uint16(r.Addr), r.Width)
	default:
		val = e.bus.ReadMMIO(r.Addr, r.Width)
	}

	return val, true, ""
}

func (e *Explorer) cpu() string {
	if e.plat.CPU == nil {
		return ""
	}

	return e.plat.CPU(e)
}

// Read takes a snapshot of all readable registers of a peripheral.
func (e *Explorer) Read(name string) (s *Snapshot, err error) {
	p, ok := e.byName[name]

	if !ok {
		return nil, fmt.Errorf("unknown peripheral %q", name)
	}

	e.Lock()
	defer e.Unlock()

	start := time.Now()

	s = &Snapshot{
		Name:   name,
		Values: make(map[string]Hex),
	}

	if p.PerCPU {
		s.CPU = e.cpu()
	}

	if s.Accessible, s.Reason = e.access(p); s.Accessible {
		for _, r := range p.Registers {
			v, ok, reason := e.readReg(r)

			if ok {
				s.Values[r.Name] = Hex(v)
			} else if r.Skip == "" {
				if s.Missing == nil {
					s.Missing = make(map[string]string)
				}
				s.Missing[r.Name] = reason
			}
		}
	}

	if p.PerCPU {
		if end := e.cpu(); end != s.CPU {
			s.CPU += " → " + end + " (migrated during read)"
		}
	}

	s.Time = start.UnixNano()
	s.Duration = time.Since(start).Nanoseconds()

	return
}

// Access describes whether a peripheral can currently be read.
type Access struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// Access evaluates, without reading any of their registers, which
// peripherals can currently be read.
func (e *Explorer) Access() map[string]Access {
	e.Lock()
	defer e.Unlock()

	res := make(map[string]Access, len(e.periphs))

	for _, p := range e.periphs {
		ok, reason := e.access(p)
		res[p.Name] = Access{ok, reason}
	}

	return res
}

// reg reads a single register by peripheral and register name, honouring all
// safety checks (the caller must hold the lock).
func (e *Explorer) reg(periph, name string) (uint64, bool) {
	p, ok := e.byName[periph]

	if !ok {
		return 0, false
	}

	if ok, _ := e.access(p); !ok {
		return 0, false
	}

	for _, r := range p.Registers {
		if r.Name == name {
			v, ok, _ := e.readReg(r)
			return v, ok
		}
	}

	return 0, false
}

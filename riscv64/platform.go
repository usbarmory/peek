// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package riscv64 provides the register explorer database for
// RISC-V 64 CPU registers (machine, supervisor, floating point and vector
// CSRs).
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package riscv64

import (
	"embed"
	"fmt"
	"strings"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

var _ = explorer.Register(&explorer.Platform{
	Name:    "riscv64",
	Title:   "RISC-V 64",
	Arch:    "riscv64",
	DB:      explorer.Sub(regsFS, "regs"),
	Bus:     hwBus,
	Detect:  riscvDetect,
	Need:    riscvNeed,
	CPU:     riscvCPU,
	Summary: riscvSummary,
})

type riscvState struct {
	misa uint64
	isa  string
}

func misaString(misa uint64) string {
	xlen := map[uint64]string{1: "rv32", 2: "rv64", 3: "rv128"}[misa>>62]
	if xlen == "" {
		xlen = "rv64"
	}

	// canonical ordering: base first, then standard extensions
	order := "iemafdqcbjtpvnhsux"
	var s strings.Builder
	s.WriteString(xlen)

	for _, c := range order {
		if (misa>>(c-'a'))&1 == 1 {
			s.WriteRune(c)
		}
	}

	return s.String()
}

func riscvDetect(e *explorer.Explorer) {
	x := &riscvState{}
	e.State = x

	// TamaGo RISC-V unikernels run in machine mode, where misa and the ID
	// CSRs are always implemented.
	x.misa, _ = e.Bus().ReadCPU("misa")
	x.isa = misaString(x.misa)

	vendor, _ := e.Bus().ReadCPU("mvendorid")
	arch, _ := e.Bus().ReadCPU("marchid")
	impl, _ := e.Bus().ReadCPU("mimpid")

	switch vendor {
	case 0x489:
		e.Model = "SiFive"
		if arch == 0x8000000000000007 {
			e.Model = "SiFive U54"
		}
	case 0x5b7:
		e.Model = "T-Head"
	case 0:
		e.Model = "RISC-V core"
	default:
		e.Model = fmt.Sprintf("RISC-V vendor %#x", vendor)
	}

	e.Family = strings.ToUpper(x.isa[:4]) + strings.ToUpper(x.isa[4:])
	e.Revision = fmt.Sprintf("%s, marchid %#x, mimpid %#x", x.isa, arch, impl)
	e.Info = append(e.Info, "machine mode", x.isa)
}

func riscvNeed(e *explorer.Explorer, token string) bool {
	misa := e.State.(*riscvState).misa
	has := func(c byte) bool { return (misa>>(c-'A'))&1 == 1 }

	switch token {
	case "smode":
		return has('S')
	case "umode":
		return has('U')
	case "fp":
		return has('F') || has('D')
	case "vector":
		return has('V')
	}

	return false
}

func riscvCPU(e *explorer.Explorer) string {
	id, ok := e.Bus().ReadCPU("mhartid")

	if !ok {
		return ""
	}

	return fmt.Sprintf("hart %d", id)
}

func riscvSummary(s *explorer.Summarizer) {
	x := s.E.State.(*riscvState)

	s.Add("CPU", "Core", s.E.Model, s.E.Revision, "CPU.mvendorid")
	s.Add("CPU", "ISA", x.isa, fmt.Sprintf("misa %#x", x.misa), "CPU.misa")
	s.Add("CPU", "Executing on", riscvCPU(s.E), "mhartid", "CPU.mhartid")

	if st, ok := s.R64("CPU", "mstatus"); ok {
		mpp := map[uint64]string{0: "U", 1: "S", 3: "M"}[explorer.Bits64(st, 11, 2)]
		s.Add("CPU", "Machine interrupts", map[bool]string{true: "enabled", false: "disabled"}[(st>>3)&1 == 1],
			fmt.Sprintf("previous privilege %s, FS %s", mpp, []string{"off", "initial", "clean", "dirty"}[explorer.Bits64(st, 13, 2)]), "CPU.mstatus")
	}

	if mie, ok := s.R64("CPU", "mie"); ok {
		mip, _ := s.R64("CPU", "mip")
		en := explorer.FlagList(mie, map[int]string{3: "software", 7: "timer", 11: "external"}, []int{3, 7, 11})
		pend := explorer.FlagList(mip, map[int]string{3: "software", 7: "timer", 11: "external"}, []int{3, 7, 11})
		s.Add("Interrupts", "Machine interrupt sources", explorer.OrNone(en), "pending: "+explorer.OrNone(pend), "CPU.mie")
	}

	if tvec, ok := s.R64("CPU", "mtvec"); ok {
		s.Add("Interrupts", "Trap vector", fmt.Sprintf("%#x", tvec&^3), []string{"direct", "vectored", "reserved", "reserved"}[tvec&3], "CPU.mtvec")
	}

	if cause, ok := s.R64("CPU", "mcause"); ok {
		epc, _ := s.R64("CPU", "mepc")
		kind := "exception"
		if cause>>63 == 1 {
			kind = "interrupt"
		}
		s.Add("Interrupts", "Last trap", fmt.Sprintf("%s %d", kind, cause&^(1<<63)), fmt.Sprintf("mepc %#x", epc), "CPU.mcause")
	}

	if cfg, ok := s.R64("CPU", "pmpcfg0"); ok {
		active := 0
		cfg2, _ := s.R64("CPU", "pmpcfg2")
		for _, c := range []uint64{cfg, cfg2} {
			for i := 0; i < 8; i++ {
				if explorer.Bits64(c, 8*i+3, 2) != 0 {
					active++
				}
			}
		}
		s.Add("Memory", "PMP regions", fmt.Sprintf("%d of 16 active", active), "physical memory protection entries 0-15", "CPU.pmpcfg0")
	}

	if satp, ok := s.R64("SUPERVISOR", "satp"); ok {
		mode := map[uint64]string{0: "bare (no translation)", 8: "Sv39", 9: "Sv48", 10: "Sv57"}[satp>>60]
		s.Add("Memory", "S-mode translation", mode, fmt.Sprintf("root PPN %#x", explorer.Bits64(satp, 0, 44)), "SUPERVISOR.satp")
	}

	if cyc, ok := s.R64("CPU", "mcycle"); ok {
		ins, _ := s.R64("CPU", "minstret")
		ipc := ""
		if cyc > 0 {
			ipc = fmt.Sprintf(", %.2f instructions per cycle", float64(ins)/float64(cyc))
		}
		s.Add("Timers", "Cycle counter", fmt.Sprintf("%d", cyc), fmt.Sprintf("%d instructions retired%s", ins, ipc), "CPU.mcycle")
	}
}

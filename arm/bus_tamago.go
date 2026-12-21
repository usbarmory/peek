// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build tamago && arm

package arm

import (
	"github.com/usbarmory/peek/explorer"
)

// defined in cp15_arm.s
func read32(addr uint32) uint32
func read16(addr uint32) uint16
func read_cpsr() uint32
func read_midr() uint32
func read_ctr() uint32
func read_mpidr() uint32
func read_revidr() uint32
func read_id_pfr0() uint32
func read_id_pfr1() uint32
func read_id_dfr0() uint32
func read_id_mmfr0() uint32
func read_id_isar0() uint32
func read_clidr() uint32
func read_sctlr() uint32
func read_actlr() uint32
func read_cpacr() uint32
func read_nsacr() uint32
func read_ttbr0() uint32
func read_ttbr1() uint32
func read_ttbcr() uint32
func read_dacr() uint32
func read_dfsr() uint32
func read_ifsr() uint32
func read_dfar() uint32
func read_ifar() uint32
func read_vbar() uint32
func read_cbar() uint32
func read_cntfrq() uint32
func read_cntp_ctl() uint32
func read_cntpct() (lo uint32, hi uint32)

var cpRegs = map[string]func() uint32{
	"CPSR":     read_cpsr,
	"MIDR":     read_midr,
	"CTR":      read_ctr,
	"MPIDR":    read_mpidr,
	"REVIDR":   read_revidr,
	"ID_PFR0":  read_id_pfr0,
	"ID_PFR1":  read_id_pfr1,
	"ID_DFR0":  read_id_dfr0,
	"ID_MMFR0": read_id_mmfr0,
	"ID_ISAR0": read_id_isar0,
	"CLIDR":    read_clidr,
	"SCTLR":    read_sctlr,
	"ACTLR":    read_actlr,
	"CPACR":    read_cpacr,
	"NSACR":    read_nsacr,
	"TTBR0":    read_ttbr0,
	"TTBR1":    read_ttbr1,
	"TTBCR":    read_ttbcr,
	"DACR":     read_dacr,
	"DFSR":     read_dfsr,
	"IFSR":     read_ifsr,
	"DFAR":     read_dfar,
	"IFAR":     read_ifar,
	"VBAR":     read_vbar,
	"CBAR":     read_cbar,
	"CNTFRQ":   read_cntfrq,
	"CNTP_CTL": read_cntp_ctl,
	"CNTPCT_LO": func() uint32 {
		lo, _ := read_cntpct()
		return lo
	},
	"CNTPCT_HI": func() uint32 {
		_, hi := read_cntpct()
		return hi
	},
}

// mmio is the bare metal bus, TamaGo runs with a flat 1:1 memory map so
// physical register addresses are directly accessed (as done by
// github.com/usbarmory/tamago/internal/reg), each read is a single LDR/LDRH.
type mmio struct{}

func (mmio) ReadMMIO(addr uint64, width int) uint64 {
	switch width {
	case 16:
		return uint64(read16(uint32(addr)))
	case 32:
		return uint64(read32(uint32(addr)))
	}

	panic("unsupported access width")
}

// x86 only address spaces, never referenced by the i.MX6UL database.
func (mmio) ReadIO(uint16, int) uint64 { panic("no I/O ports") }
func (mmio) ReadMSR(uint32) uint64     { panic("no MSRs") }
func (mmio) CPUID(uint32, uint32) (eax, ebx, ecx, edx uint32) {
	panic("no CPUID")
}

func (mmio) ReadCPU(name string) (uint64, bool) {
	if fn, ok := cpRegs[name]; ok {
		return uint64(fn()), true
	}

	return 0, false
}

func (mmio) Simulated() bool {
	return false
}

var hwBus explorer.Bus = mmio{}

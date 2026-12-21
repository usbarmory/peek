// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build tamago && riscv64

package riscv64

import (
	"github.com/usbarmory/peek/explorer"
)

// defined in regs_riscv64.s
func mmio8(addr uint64) uint8
func mmio16(addr uint64) uint16
func mmio32(addr uint64) uint32
func mmio64(addr uint64) uint64

// sysBus is the bare metal bus, each access is a single load or system
// register read instruction (see tools/gen_sysregs.py).
type sysBus struct{}

func (sysBus) ReadMMIO(addr uint64, width int) uint64 {
	switch width {
	case 8:
		return uint64(mmio8(addr))
	case 16:
		return uint64(mmio16(addr))
	case 32:
		return uint64(mmio32(addr))
	case 64:
		return mmio64(addr)
	}

	panic("unsupported access width")
}

// I/O ports do not exist on this architecture.
func (sysBus) ReadIO(uint16, int) uint64 { panic("no I/O ports") }

// x86 only address spaces, never referenced by the riscv64 database.
func (sysBus) ReadMSR(uint32) uint64 {
	panic("no MSRs")
}

func (sysBus) CPUID(uint32, uint32) (eax, ebx, ecx, edx uint32) {
	panic("no CPUID")
}

func (sysBus) ReadCPU(name string) (uint64, bool) {
	if fn, ok := sysRegs[name]; ok {
		return fn(), true
	}

	return 0, false
}

func (sysBus) Simulated() bool {
	return false
}

var hwBus explorer.Bus = sysBus{}

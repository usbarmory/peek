// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build tamago && amd64

package amd64

import (
	"encoding/binary"

	"github.com/usbarmory/peek/explorer"
)

// defined in regs_amd64.s
func mmio8(addr uint64) uint8
func mmio16(addr uint64) uint16
func mmio32(addr uint64) uint32
func mmio64(addr uint64) uint64
func in8(port uint16) uint8
func in16(port uint16) uint16
func in32(port uint16) uint32
func rdmsr(index uint32) uint64
func cpuid(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)
func read_rflags() uint64
func read_tsc() uint64
func read_cr0() uint64
func read_cr2() uint64
func read_cr3() uint64
func read_cr4() uint64
func read_cr8() uint64
func read_dr7() uint64
func read_xcr0() (val uint64, ok bool)
func sgdt(p *[10]byte)
func sidt(p *[10]byte)
func read_tr() uint16
func read_ldtr() uint16
func read_seg(n int) uint16

func descriptorTable(fn func(*[10]byte), base bool) uint64 {
	var b [10]byte

	fn(&b)

	if base {
		return binary.LittleEndian.Uint64(b[2:])
	}

	return uint64(binary.LittleEndian.Uint16(b[0:]))
}

var x86Regs = map[string]func() uint64{
	"RFLAGS":     read_rflags,
	"TSC":        read_tsc,
	"CR0":        read_cr0,
	"CR2":        read_cr2,
	"CR3":        read_cr3,
	"CR4":        read_cr4,
	"CR8":        read_cr8,
	"DR7":        read_dr7,
	"GDTR_BASE":  func() uint64 { return descriptorTable(sgdt, true) },
	"GDTR_LIMIT": func() uint64 { return descriptorTable(sgdt, false) },
	"IDTR_BASE":  func() uint64 { return descriptorTable(sidt, true) },
	"IDTR_LIMIT": func() uint64 { return descriptorTable(sidt, false) },
	"TR":         func() uint64 { return uint64(read_tr()) },
	"LDTR":       func() uint64 { return uint64(read_ldtr()) },
	"ES":         func() uint64 { return uint64(read_seg(0)) },
	"CS":         func() uint64 { return uint64(read_seg(1)) },
	"SS":         func() uint64 { return uint64(read_seg(2)) },
	"DS":         func() uint64 { return uint64(read_seg(3)) },
	"FS":         func() uint64 { return uint64(read_seg(4)) },
	"GS":         func() uint64 { return uint64(read_seg(5)) },
}

// x86Bus is the bare metal bus, TamaGo runs with an identity mapped address
// space covering the low 4 GB (device memory uncacheable).
type x86Bus struct{}

func (x86Bus) ReadMMIO(addr uint64, width int) uint64 {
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

func (x86Bus) ReadIO(port uint16, width int) uint64 {
	switch width {
	case 8:
		return uint64(in8(port))
	case 16:
		return uint64(in16(port))
	case 32:
		return uint64(in32(port))
	}

	panic("unsupported access width")
}

func (x86Bus) ReadMSR(index uint32) uint64 {
	return rdmsr(index)
}

func (x86Bus) CPUID(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32) {
	return cpuid(leaf, subleaf)
}

func (x86Bus) ReadCPU(name string) (uint64, bool) {
	if name == "XCR0" {
		return read_xcr0()
	}

	if fn, ok := x86Regs[name]; ok {
		return fn(), true
	}

	return 0, false
}

func (x86Bus) Simulated() bool {
	return false
}

var hwBus explorer.Bus = x86Bus{}

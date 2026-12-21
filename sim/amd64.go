// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package sim

import (
	"encoding/binary"
	"fmt"
	"sync"
	"time"

	"github.com/usbarmory/peek/explorer"
)

// x86SimBus simulates an x86-64 virtual machine running a TamaGo unikernel.
// Unlike real hardware it is strict: reading an MSR that the simulated CPU
// does not enumerate panics (as #GP would on hardware), which lets tests
// prove that MSR accesses are correctly gated by CPUID.
type x86SimBus struct {
	sync.Mutex

	start time.Time
	tscHz float64
	hpet  bool

	cpuid map[[2]uint32][4]uint32
	msr   map[uint32]uint64
	io    map[uint16]uint64
	mmio  map[uint64]uint64
	cpu   map[string]uint64
}

func bitsOf(n ...int) (v uint32) {
	for _, b := range n {
		v |= 1 << b
	}
	return
}

func sig4(s string) (r [3]uint32) {
	b := make([]byte, 12)
	copy(b, s)
	for i := range r {
		r[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return
}

func (b *x86SimBus) brand(s string) {
	buf := make([]byte, 48)
	copy(buf, s)
	for i := uint32(0); i < 3; i++ {
		var r [4]uint32
		for j := range r {
			r[j] = binary.LittleEndian.Uint32(buf[16*i+4*uint32(j):])
		}
		b.cpuid[[2]uint32{0x80000002 + i, 0}] = r
	}
}

func (b *x86SimBus) hypervisor(sig string, max uint32) {
	s := sig4(sig)
	b.cpuid[[2]uint32{0x40000000, 0}] = [4]uint32{max, s[0], s[1], s[2]}
}

// x86Sim returns a simulated x86-64 machine for one of the variants:
// "kvm-intel" (QEMU microvm, Sapphire Rapids host, HPET), "kvm-amd-sev"
// (AMD EPYC SEV guest, no HPET), "tcg" (QEMU TCG emulation), "sev-snp" (AMD
// SEV-SNP guest).
func x86Sim(variant string) explorer.Bus {
	b := &x86SimBus{
		start: time.Now(),
		cpuid: map[[2]uint32][4]uint32{},
		io: map[uint16]uint64{
			0x3fb: 0x03, 0x3f9: 0x00, 0x3fc: 0x0b, 0x3ff: 0x00, // COM1 8N1, DTR|RTS|OUT2
			0x92: 0x02, 0x61: 0x20,
		},
		mmio: map[uint64]uint64{},
		cpu: map[string]uint64{
			"RFLAGS": 0x202, "CR0": 0x80050033, "CR2": 0, "CR3": 0x10000000,
			"CR4": 0x00040620, "CR8": 0, "XCR0": 0x7, "DR7": 0x400,
			"GDTR_BASE": 0x10003000, "GDTR_LIMIT": 0x27, "IDTR_BASE": 0x10004000,
			"IDTR_LIMIT": 0xfff, "CS": 0x08, "SS": 0x10, "DS": 0x10, "ES": 0x10,
			"FS": 0x10, "GS": 0x10, "TR": 0, "LDTR": 0,
		},
		msr: map[uint32]uint64{
			0x1b: 0xfee00900, 0x174: 0, 0x175: 0, 0x176: 0,
			0x179: 0x0000000a, 0x17a: 0,
			0x277: 0x0007040600070406,
			0xfe:  0x508, 0x2ff: 0xc06,
			0x250: 0x0606060606060606, 0x258: 0x0606060606060606, 0x259: 0,
			0xc0000080: 0xd01, 0xc0000081: 0x0023001000000000, 0xc0000082: 0, 0xc0000084: 0,
			0xc0000100: 0x10a3c000, 0xc0000101: 0, 0xc0000102: 0, 0xc0000103: 0,
		},
	}

	for i := uint32(0); i < 8; i++ {
		b.msr[0x268+i] = 0
		b.msr[0x200+2*i] = 0
		b.msr[0x201+2*i] = 0
	}

	// one uncacheable 1 GB MMIO hole below 4 GB
	b.msr[0x200] = 0xc0000000
	b.msr[0x201] = 0xffffc0000800

	// Local APIC (xAPIC mode)
	lapic := map[uint64]uint64{
		0x20: 0, 0x30: 0x01050014, 0x80: 0, 0x90: 0, 0xa0: 0, 0xd0: 0x01000000,
		0xe0: 0xffffffff, 0xf0: 0x1ff, 0x280: 0, 0x300: 0x000c4500, 0x310: 0,
		0x320: 0x000400ec, 0x350: 0x00010700, 0x360: 0x00000400, 0x370: 0x00010000,
		0x380: 0, 0x390: 0, 0x3e0: 0xb,
	}
	for off, v := range lapic {
		b.mmio[0xfee00000+off] = v
	}
	b.mmio[0xfee00200+0x10*1] = 1 << 0 // vector 32 pending in IRR

	b.mmio[0xfec00000] = 0x10 // IOAPIC IOREGSEL

	switch variant {
	case "kvm-amd-sev", "sev-snp":
		b.tscHz = 2.4e9
		v := sig4("AuthenticAMD")
		b.cpuid[[2]uint32{0, 0}] = [4]uint32{0x10, v[0], v[2], v[1]}
		b.cpuid[[2]uint32{1, 0}] = [4]uint32{0x00a10f11, 0x00010800,
			bitsOf(0, 1, 9, 12, 13, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31),
			bitsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 16, 17, 19, 23, 24, 25, 26)}
		b.cpuid[[2]uint32{7, 0}] = [4]uint32{0, bitsOf(0, 3, 5, 7, 8, 9, 10, 16, 17, 18, 19, 20, 21, 23, 24, 28, 29, 30, 31),
			bitsOf(1, 2, 6, 8, 9, 10, 11, 12, 14, 22), bitsOf(4)}
		b.cpuid[[2]uint32{0xd, 0}] = [4]uint32{0xe7, 2440, 2440, 0}
		b.cpuid[[2]uint32{0xd, 1}] = [4]uint32{0xf, 0, 0, 0}
		b.cpuid[[2]uint32{0x80000000, 0}] = [4]uint32{0x80000021, v[0], v[2], v[1]}
		b.cpuid[[2]uint32{0x80000001, 0}] = [4]uint32{0x00a10f11, 0, bitsOf(0, 1, 5, 6, 7, 8, 22), bitsOf(11, 20, 22, 25, 26, 27, 29)}
		b.cpuid[[2]uint32{0x80000007, 0}] = [4]uint32{0, 0, 0, bitsOf(8)}
		b.cpuid[[2]uint32{0x80000008, 0}] = [4]uint32{0x3030, bitsOf(0, 2, 9, 12, 14, 15, 24), 0, 0}
		b.cpuid[[2]uint32{0x8000001f, 0}] = [4]uint32{bitsOf(1, 3, 4), 51 | 1<<6, 0, 0}
		b.brand("AMD EPYC 9654 96-Core Processor")
		b.hypervisor("KVMKVMKVM", 0x40000001)
		b.cpuid[[2]uint32{0x40000001, 0}] = [4]uint32{bitsOf(0, 1, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 24), 0, 0, 0}
		b.msr[0x48] = 0
		b.msr[0xc0010131] = 1 // SEV
		if variant == "sev-snp" {
			b.msr[0xc0010131] = 0x7
		}
		b.msr[0x11], b.msr[0x12] = 0, 0
		b.msr[0x4b564d00], b.msr[0x4b564d01] = 0x10091000, 0x10090001
		b.msr[0x4b564d02], b.msr[0x4b564d03], b.msr[0x4b564d04] = 0, 0, 0

	case "tcg":
		b.tscHz = 1e9
		v := sig4("AuthenticAMD")
		b.cpuid[[2]uint32{0, 0}] = [4]uint32{0xd, v[0], v[2], v[1]}
		b.cpuid[[2]uint32{1, 0}] = [4]uint32{0x000663, 0x00000800,
			bitsOf(0, 13, 23, 31), bitsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 16, 17, 19, 23, 24, 25, 26)}
		b.cpuid[[2]uint32{0x80000000, 0}] = [4]uint32{0x8000000a, v[0], v[2], v[1]}
		b.cpuid[[2]uint32{0x80000001, 0}] = [4]uint32{0x000663, 0, bitsOf(0, 2, 5, 6), bitsOf(11, 20, 29)}
		b.cpuid[[2]uint32{0x80000008, 0}] = [4]uint32{0x3028, 0, 0, 0}
		b.brand("QEMU Virtual CPU version 2.5+")
		b.hypervisor("TCGTCGTCGTCG", 0x40000001)
		b.cpu["XCR0"] = 0
		b.cpu["CR4"] = 0x00000620

	default: // kvm-intel
		b.tscHz = 2e9
		b.hpet = true
		v := sig4("GenuineIntel")
		b.cpuid[[2]uint32{0, 0}] = [4]uint32{0x1f, v[0], v[2], v[1]}
		b.cpuid[[2]uint32{1, 0}] = [4]uint32{0x000806f8, 0x00010800, 0xfffa3203, 0x0f8bfbff}
		b.cpuid[[2]uint32{6, 0}] = [4]uint32{0x4, 0, 0, 0}
		b.cpuid[[2]uint32{7, 0}] = [4]uint32{0x2,
			bitsOf(0, 1, 3, 5, 7, 8, 9, 10, 16, 17, 18, 19, 20, 21, 23, 24, 28, 29, 30, 31),
			bitsOf(1, 2, 3, 6, 8, 9, 10, 11, 12, 14, 16, 22, 27, 28),
			bitsOf(4, 10, 14, 16, 22, 23, 24, 25, 26, 27, 28, 29, 31)}
		b.cpuid[[2]uint32{0xb, 0}] = [4]uint32{0, 1, 0x100, 0}
		b.cpuid[[2]uint32{0xd, 0}] = [4]uint32{0x602e7, 2696, 11008, 0}
		b.cpuid[[2]uint32{0xd, 1}] = [4]uint32{0xf, 0, 0, 0}
		b.cpuid[[2]uint32{0x80000000, 0}] = [4]uint32{0x80000008, 0, 0, 0}
		b.cpuid[[2]uint32{0x80000001, 0}] = [4]uint32{0, 0, 0x121, 0x2c100800}
		b.cpuid[[2]uint32{0x80000007, 0}] = [4]uint32{0, 0, 0, 0x100}
		b.cpuid[[2]uint32{0x80000008, 0}] = [4]uint32{0x3934, 0x0100d000, 0, 0}
		b.brand("Intel(R) Xeon(R) Platinum 8480+")
		b.hypervisor("KVMKVMKVM", 0x40000010)
		b.cpuid[[2]uint32{0x40000001, 0}] = [4]uint32{bitsOf(0, 1, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 24), 0, 0, 0}
		b.cpuid[[2]uint32{0x40000010, 0}] = [4]uint32{2000000, 1000000, 0, 0}
		b.cpu["XCR0"] = 0x2e7
		b.msr[0x3b] = 0
		b.msr[0x48] = 0x4
		b.msr[0x10a] = uint64(bitsOf(0, 1, 3, 5, 8, 13, 14, 15, 17, 19, 20, 24, 26, 27))
		b.msr[0x1a0] = 0x1801
		b.msr[0x11], b.msr[0x12] = 0, 0
		b.msr[0x4b564d00], b.msr[0x4b564d01] = 0x10091000, 0x10090001
		b.msr[0x4b564d02], b.msr[0x4b564d03], b.msr[0x4b564d04] = 0, 0, 0

		// HPET (QEMU: 100 MHz, 3 timers, vendor 0x8086)
		b.mmio[0xfed00000] = 0x00989680_8086a201
		b.mmio[0xfed00010] = 0x1
		b.mmio[0xfed00020] = 0
		for i := uint64(0); i < 3; i++ {
			b.mmio[0xfed00100+0x20*i] = 0x00f00000_00000030
			b.mmio[0xfed00108+0x20*i] = 0xffffffffffffffff
		}
	}

	return b
}

func (b *x86SimBus) tsc() uint64 {
	return uint64(time.Since(b.start).Seconds()*b.tscHz) + uint64(7*b.tscHz)
}

func (b *x86SimBus) ReadMMIO(addr uint64, width int) uint64 {
	b.Lock()
	defer b.Unlock()

	if addr == 0xfed000f0 && b.hpet {
		return uint64(time.Since(b.start).Nanoseconds()/10) + 700000000
	}

	if v, ok := b.mmio[addr]; ok {
		if width < 64 {
			v &= 1<<width - 1
		}
		return v
	}

	// 64-bit registers accessed as 32-bit (probe of HPET capabilities)
	if v, ok := b.mmio[addr&^7]; ok && width == 32 {
		return (v >> (8 * (addr & 4))) & 0xffffffff
	}

	return 0
}

func (b *x86SimBus) ReadIO(port uint16, width int) uint64 {
	if v, ok := b.io[port]; ok {
		return v
	}

	return 1<<width - 1
}

func (b *x86SimBus) ReadMSR(index uint32) uint64 {
	if index == 0x10 {
		return b.tsc()
	}

	v, ok := b.msr[index]

	if !ok {
		panic(fmt.Sprintf("#GP: RDMSR of non-existent MSR %#x", index))
	}

	return v
}

func (b *x86SimBus) CPUID(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32) {
	r, ok := b.cpuid[[2]uint32{leaf, subleaf}]

	if !ok {
		r = b.cpuid[[2]uint32{leaf, 0}]
	}

	return r[0], r[1], r[2], r[3]
}

func (b *x86SimBus) ReadCPU(name string) (uint64, bool) {
	if name == "TSC" {
		return b.tsc(), true
	}

	if name == "XCR0" && (b.cpu["CR4"]>>18)&1 == 0 {
		panic("#UD: XGETBV with CR4.OSXSAVE=0")
	}

	v, ok := b.cpu[name]
	return v, ok
}

func (b *x86SimBus) Simulated() bool {
	return true
}

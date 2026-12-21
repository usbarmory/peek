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

	"github.com/usbarmory/peek/arm64"
	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/loong64"
	"github.com/usbarmory/peek/riscv64"
)

// strictSim is a simulated target which, like the hardware, traps
// (panics) on accesses to unimplemented CPU registers. The trap callback
// decides, from the simulated CPU state, whether a register access would be
// UNDEFINED / illegal.
type strictSim struct {
	sync.Mutex

	soc   string
	start time.Time

	cpu   map[string]uint64
	live  map[string]func(t time.Duration) uint64
	trap  func(b *strictSim, name string) string
	mmio  map[uint64]uint64
	mlive map[uint64]func(t time.Duration) uint64
	io    map[uint16]uint64
	ioOK  bool
}

func newStrictSim(soc string) *strictSim {
	return &strictSim{
		soc:   soc,
		start: time.Now(),
		cpu:   map[string]uint64{},
		live:  map[string]func(time.Duration) uint64{},
		mmio:  map[uint64]uint64{},
		mlive: map[uint64]func(time.Duration) uint64{},
		io:    map[uint16]uint64{},
	}
}

func (b *strictSim) SoC() string { return b.soc }

func (b *strictSim) ReadCPU(name string) (uint64, bool) {
	b.Lock()
	defer b.Unlock()

	if b.trap != nil {
		if why := b.trap(b, name); why != "" {
			panic(fmt.Sprintf("trap reading %s: %s", name, why))
		}
	}

	if fn, ok := b.live[name]; ok {
		return fn(time.Since(b.start)), true
	}

	v, ok := b.cpu[name]

	if !ok {
		panic(fmt.Sprintf("trap reading %s: not implemented", name))
	}

	return v, true
}

func (b *strictSim) ReadMMIO(addr uint64, width int) uint64 {
	b.Lock()
	defer b.Unlock()

	if fn, ok := b.mlive[addr]; ok {
		return fn(time.Since(b.start))
	}

	v := b.mmio[addr]

	if width < 64 {
		v &= 1<<width - 1
	}

	return v
}

func (b *strictSim) ReadIO(port uint16, width int) uint64 {
	if !b.ioOK {
		panic(fmt.Sprintf("trap reading I/O space %#x: not implemented", port))
	}

	return b.io[port]
}

func (b *strictSim) ReadMSR(index uint32) uint64 {
	panic(fmt.Sprintf("trap: RDMSR %#x on non-x86 target", index))
}

func (b *strictSim) CPUID(uint32, uint32) (eax, ebx, ecx, edx uint32) {
	panic("trap: CPUID on non-x86 target")
}

func (b *strictSim) Simulated() bool {
	return true
}

// nxpUART sets an i.MX UART configured as 115200 8N1 console.
func nxpUART(b *strictSim, base uint64) {
	for off, v := range map[uint64]uint64{0x80: 0x1, 0x84: 0x4027, 0x88: 0x704, 0x8c: 0x8000, 0x90: 0xa81,
		0x94: 0x2040, 0x98: 0x4008, 0x9c: 0x2b, 0xa4: 0xf, 0xa8: 0x2b5, 0xb0: 0x13880, 0xb4: 0x60} {
		b.mmio[base+off] = v
	}
}

// arm64Sim: "imx8mp" (Cortex-A53 on i.MX8M Plus), "cortex-a72" (GICv3
// system register interface disabled, no SoC), "cortex-a53-nogic" (no GIC
// system registers, no PMU, FP disabled, no SoC).
func arm64Sim(variant string) explorer.Bus {
	b := newStrictSim("none")

	for _, n := range arm64.SysRegNames {
		b.cpu[n] = 0
	}

	cnt := func(t time.Duration) uint64 { return uint64(t.Seconds()*8e6) + 12*8e6 }
	b.live["CNTPCT_EL0"] = cnt
	b.live["CNTVCT_EL0"] = cnt
	b.live["PMCCNTR_EL0"] = func(t time.Duration) uint64 { return uint64(t.Seconds() * 1.6e9) }

	b.cpu["CurrentEL"] = 1 << 2
	b.cpu["DAIF"] = 0x300
	b.cpu["SPSel"] = 1
	b.cpu["MPIDR_EL1"] = 0x80000000
	b.cpu["ID_AA64PFR0_EL1"] = 0x01002222 // EL0-3 AArch64+32, FP, AdvSIMD, GICv3
	b.cpu["ID_AA64DFR0_EL1"] = 0x10305106
	b.cpu["ID_AA64ISAR0_EL1"] = 0x11120
	b.cpu["ID_AA64MMFR0_EL1"] = 0x1122
	b.cpu["CTR_EL0"] = 0x84448004
	b.cpu["DCZID_EL0"] = 0x4
	b.cpu["CLIDR_EL1"] = 0x0a200023
	b.cpu["SCTLR_EL1"] = 0x30d0199d
	b.cpu["CPACR_EL1"] = 0x300000
	b.cpu["TTBR0_EL1"] = 0x40000000
	b.cpu["TCR_EL1"] = 0x00000005b5103510 | 0x10
	b.cpu["MAIR_EL1"] = 0x000000000044ff00
	b.cpu["VBAR_EL1"] = 0x40008000
	b.cpu["CNTFRQ_EL0"] = 8000000
	b.cpu["CNTP_CTL_EL0"] = 0x1
	b.cpu["CNTKCTL_EL1"] = 0x3
	b.cpu["PMCR_EL0"] = 0x41033000
	b.cpu["ICC_SRE_EL1"] = 0x7
	b.cpu["ICC_PMR_EL1"] = 0xf8
	b.cpu["ICC_CTLR_EL1"] = 0x400
	b.cpu["ICC_IGRPEN1_EL1"] = 0x1
	b.cpu["ICC_RPR_EL1"] = 0xff
	b.cpu["ICC_HPPIR1_EL1"] = 0x3ff
	b.cpu["OSLSR_EL1"] = 0x8

	switch variant {
	case "cortex-a72":
		b.cpu["MIDR_EL1"] = 0x410fd083
		b.cpu["ID_AA64PFR0_EL1"] = 0x1100000001002222
		b.cpu["ICC_SRE_EL1"] = 0x0
	case "cortex-a53-nogic":
		b.cpu["MIDR_EL1"] = 0x410fd034
		b.cpu["ID_AA64PFR0_EL1"] = 0x00002222
		b.cpu["ID_AA64DFR0_EL1"] = 0x10305006
		b.cpu["CPACR_EL1"] = 0
	default: // imx8mp
		b.soc = "imx8mp"
		b.cpu["MIDR_EL1"] = 0x410fd034

		b.mmio[imx8mpDIGPROG] = 0x00824110
		for i := uint64(0); i < 96; i++ {
			b.mmio[0x30384000+0x10*i] = 0x3
		}
		// UART3/4 clock root gated
		b.mmio[0x303844b0], b.mmio[0x303844c0] = 0, 0
		nxpUART(b, 0x30890000)
		b.mmio[0x38800000] = 0x37
		b.mmio[0x38800004] = 0x037a0004
		b.mmio[0x38800008] = 0x0200143b
		b.mmio[0x38800100] = 0x0000ffff
		b.mmio[0x38800104] = 0x40000
		b.mmio[0x3880ffe8] = 0x30
		b.mmio[0x38880004] = 0x0200043b
		b.mmio[0x38880008] = 0x0000000000000010
		b.mmio[0x38890100] = 0x08000000
		b.mmio[0x30370014] = 0x80000b00
		b.mmio[0x30b50024] = 0xff8d0088
		b.mmio[0x30280000] = 0x30
		// OCOTP: UID, 1800 MHz industrial grade, HAB open
		b.mmio[0x30350420], b.mmio[0x30350430] = 0x12345678, 0x9abcdef0
		b.mmio[0x30350440] = 5<<8 | 2<<5
		b.mmio[0x30350e00], b.mmio[0x30350e10] = 0x0badc0de, 0x00c0ffee
	}

	b.trap = func(b *strictSim, name string) string {
		pfr0, dfr0, cpacr := b.cpu["ID_AA64PFR0_EL1"], b.cpu["ID_AA64DFR0_EL1"], b.cpu["CPACR_EL1"]

		switch name {
		case "PMCR_EL0", "PMCNTENSET_EL0", "PMCCNTR_EL0", "PMUSERENR_EL0":
			if v := explorer.Bits64(dfr0, 8, 4); v == 0 || v == 0xf {
				return "PMU not implemented"
			}
		case "FPCR", "FPSR":
			if explorer.Bits64(cpacr, 20, 2) != 3 {
				return "FP access trapped by CPACR_EL1.FPEN"
			}
		case "ICC_SRE_EL1":
			if explorer.Bits64(pfr0, 24, 4) == 0 {
				return "GIC system registers not implemented"
			}
		}

		if len(name) > 4 && name[:4] == "ICC_" && name != "ICC_SRE_EL1" {
			if explorer.Bits64(pfr0, 24, 4) == 0 || b.cpu["ICC_SRE_EL1"]&1 == 0 {
				return "GIC system register interface disabled"
			}
		}

		return ""
	}

	return b
}

// riscvSim: "fu540" (SiFive U54 RV64GC with S/U modes on the FU540),
// "rv64imac" (M/U-mode only core without FPU, no SoC).
func riscvSim(variant string) explorer.Bus {
	b := newStrictSim("none")

	for _, n := range riscv64.SysRegNames {
		b.cpu[n] = 0
	}

	b.live["mcycle"] = func(t time.Duration) uint64 { return uint64(t.Seconds() * 1e9) }
	b.live["minstret"] = func(t time.Duration) uint64 { return uint64(t.Seconds() * 0.7e9) }

	b.cpu["mstatus"] = 0x0000000a00001880 | 1<<3 // MPP=M, MPIE, MIE, FS=initial (when F)
	b.cpu["mie"] = 0x888
	b.cpu["mip"] = 0x80
	b.cpu["mtvec"] = 0x80010400
	b.cpu["mcause"] = 0x8000000000000007
	b.cpu["mepc"] = 0x80041234
	b.cpu["pmpcfg0"] = 0x1f
	b.cpu["pmpaddr0"] = 0x3fffffffffffff

	switch variant {
	case "rv64imac":
		b.cpu["misa"] = 2<<62 | uint64(1<<('I'-'A')|1<<('M'-'A')|1<<('A'-'A')|1<<('C'-'A')|1<<('U'-'A'))
		b.cpu["mstatus"] &^= 3 << 13
	default: // fu540
		b.soc = "fu540"
		b.cpu["misa"] = 2<<62 | uint64(1<<('I'-'A')|1<<('M'-'A')|1<<('A'-'A')|1<<('F'-'A')|1<<('D'-'A')|1<<('C'-'A')|1<<('S'-'A')|1<<('U'-'A'))
		b.cpu["mvendorid"] = 0x489
		b.cpu["marchid"] = 0x8000000000000007
		b.cpu["mimpid"] = 0x20181004
		b.cpu["mhartid"] = 1
		b.cpu["mstatus"] |= 1 << 13

		// PRCI: core PLL 1 GHz (33.33 MHz / 1 * 2 x 60 / 4)
		b.mmio[0x10000000] = 0xc0000000
		b.mmio[0x10000004] = 0x80000000 | 2<<15 | 59<<6
		b.mmio[0x1000000c] = 0x80000000 | 2<<15 | 55<<6
		b.mmio[0x10000024] = 0
		// UART0 115200 at tlclk 500 MHz
		b.mmio[0x10010008] = 0x1
		b.mmio[0x1001000c] = 0x1
		b.mmio[0x10010018] = 4339
		// CLINT
		b.mlive[0x0200bff8] = func(t time.Duration) uint64 { return uint64(t.Seconds()*1e6) + 5e6 }
		b.mmio[0x02004008] = 0xffffffffffffffff
		// PLIC: UART0 (source 4) enabled for hart 0 M-mode
		b.mmio[0x0c000010] = 1
		b.mmio[0x0c002000] = 1 << 4
	}

	b.trap = func(b *strictSim, name string) string {
		misa, st := b.cpu["misa"], b.cpu["mstatus"]
		has := func(c byte) bool { return (misa>>(c-'A'))&1 == 1 }

		switch name {
		case "sstatus", "sie", "sip", "stvec", "scounteren", "sscratch", "sepc", "scause", "stval", "satp", "medeleg", "mideleg":
			if !has('S') {
				return "S-mode not implemented"
			}
		case "mcounteren":
			if !has('U') {
				return "U-mode not implemented"
			}
		case "fcsr":
			if !has('F') && !has('D') {
				return "no FPU"
			}
			if explorer.Bits64(st, 13, 2) == 0 {
				return "mstatus.FS is Off"
			}
		case "vl", "vtype", "vlenb":
			if !has('V') || explorer.Bits64(st, 9, 2) == 0 {
				return "vector unit not enabled"
			}
		}

		return ""
	}

	return b
}

// loongSim: "ls3a5000" (QEMU virt LA464 with LS7A), "la464-noiocsr" (no
// IOCSR support, no SoC).
func loongSim(variant string) explorer.Bus {
	b := newStrictSim("none")

	for _, n := range loong64.SysRegNames {
		b.cpu[n] = 0
	}

	b.cpu["CRMD"] = 0x0c   // PLV0, IE, DA
	b.cpu["EUEN"] = 0x1    // FPU enabled
	b.cpu["ECFG"] = 0x0800 // timer interrupt
	b.cpu["ESTAT"] = 0x0
	b.cpu["EENTRY"] = 0x1010000
	b.cpu["PRCFG1"] = 0x72f8
	b.cpu["TCFG"] = 0x3 | 100000<<2
	b.cpu["DMW0"] = 0x9000000000000011
	b.cpu["DMW1"] = 0x8000000000000001
	b.cpu["CPUCFG0"] = 0x14c010
	b.cpu["CPUCFG1"] = 0x3f2f2fe
	b.cpu["CPUCFG2"] = 0x7ccfc7
	b.cpu["CPUCFG4"] = 100000000
	b.cpu["CPUCFG5"] = 0x10001
	b.live["STABLE_COUNTER"] = func(t time.Duration) uint64 { return uint64(t.Seconds()*1e8) + 9e8 }
	b.live["TVAL"] = func(t time.Duration) uint64 { return 400000 - uint64(t.Microseconds()*100)%400000 }

	switch variant {
	case "la464-noiocsr":
		b.cpu["CPUCFG1"] &^= 1 << 3
	default: // ls3a5000
		b.soc = "ls3a5000"
		b.ioOK = true
		b.io[0x8] = 0x9fb
		b.io[0x10] = binary.LittleEndian.Uint64([]byte("Loongson"))
		b.io[0x20] = binary.LittleEndian.Uint64([]byte("3A5000\x00\x00"))
		b.io[0x1600] = 0xffff

		// 16550 UART (byte registers)
		b.mmio[0x1fe001e3] = 0x03
		b.mmio[0x1fe001e4] = 0x0b
		// PCH PIC: inputs 0-15 unmasked
		b.mmio[0x10000004] = 0x003f0001
		b.mmio[0x10000020] = 0xffff0000
		b.mmio[0x10000024] = 0xffffffff
		// RTC TOY: 2026-12-18 23:42:07
		b.mmio[0x100d012c] = 18<<21 | 12<<26 | 23<<16 | 42<<10 | 7<<4
		b.mmio[0x100d0130] = 126
		b.mmio[0x100d0140] = 1<<11 | 1<<8 | 1<<13
	}

	return b
}

// imx8mpDIGPROG is the i.MX8MP ANATOP DIGPROG register address.
const imx8mpDIGPROG = 0x30360800

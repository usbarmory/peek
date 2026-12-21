// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package sim

import (
	"math"
	"sync"
	"time"

	"github.com/usbarmory/peek/explorer"
)

// imx6ulSimBus is a simulated i.MX6UL family register file, it is used when the
// package is built for a hosted OS to develop and demo the web interface
// without hardware. Registers not explicitly modeled read as zero.
type imx6ulSimBus struct {
	sync.Mutex
	regs  map[uint32]uint32
	start time.Time
}

func imx6ulSim(family string) explorer.Bus {
	b := &imx6ulSimBus{start: time.Now(), regs: map[uint32]uint32{
		// CCM
		0x020c4000: 0x040116ff, 0x020c4008: 0x00000020, 0x020c4010: 0x00000000,
		0x020c4014: 0x00018900, 0x020c4018: 0x00040324, 0x020c401c: 0x07800040,
		0x020c4020: 0x03192f06, 0x020c4024: 0x00010800, 0x020c4038: 0x00000000,
		0x020c4054: 0x00000078, 0x020c4060: 0x000a0001,
		0x020c4068: 0xffffffff, 0x020c406c: 0xffffffff, 0x020c4070: 0xffffffff,
		0x020c4074: 0xffffffff, 0x020c4078: 0xff0fffff, 0x020c407c: 0xffffffff,
		0x020c4080: 0xffffffff,
		// CCM_ANALOG PLLs
		0x020c8000: 0x8000204b, 0x020c8010: 0x80003040, 0x020c8020: 0x80003040,
		0x020c8030: 0x80002001, 0x020c8070: 0x00011006, 0x020c80a0: 0x0001100c,
		0x020c80e0: 0x80202005, 0x020c80f0: 0x1311100c, 0x020c8100: 0x3018101b,
		// PMU
		0x020c8110: 0x00001073, 0x020c8120: 0x00000f74, 0x020c8130: 0x00001073,
		0x020c8140: 0x00480012, 0x020c8150: 0x04000000, 0x020c8160: 0x00030000,
		0x020c8170: 0x00272727,
		// TEMPMON
		0x020c8180: 0x4e557105, 0x020c8190: 0x00000001, 0x020c8290: 0x05780500,
		// USB analog
		0x020c81c0: 0x0000000e, 0x020c81f0: 0x40000002, 0x020c8250: 0x00000002,
		// SRC
		0x020d8000: 0x00000521, 0x020d8004: 0x00004860, 0x020d8008: 0x00000001,
		0x020d801c: 0x02000001,
		// IOMUXC GPR
		0x020e4004: 0x0f460005, 0x020e4024: 0x00000000,
		// MMDC
		0x021b0000: 0x84180000, 0x021b0004: 0x0002556d, 0x021b000c: 0x676b52f3,
		0x021b0010: 0xb66d0b63, 0x021b0014: 0x01ff00db, 0x021b0018: 0x00201740,
		0x021b0020: 0x00007800, 0x021b0030: 0x006b1023, 0x021b0040: 0x00000047,
		0x021b0404: 0x00011006,
		// SNVS
		0x020cc014: 0x80001b00, 0x020cc038: 0x00000021, 0x020cc04c: 0x80000000,
		0x020cc064: 0x41736166, 0x020ccbf8: 0x003e0300, 0x020ccbfc: 0x00000000,
		// OCOTP
		0x021bc010: 0x060d9755, 0x021bc090: 0x06000000,
		0x021bc410: 0x6a8b3c21, 0x021bc420: 0x1b2c9a07, 0x021bc440: 0x000b0000,
		0x021bc4e0: 0x5a04e569,
		0x021bc620: 0x00000000, 0x021bc630: 0x00000000,
		// CSU
		0x021c0000: 0x00330033,
		// GIC
		0x00a01000: 0x00000001, 0x00a01004: 0x00000404, 0x00a01008: 0x0200143b,
		0x00a01100: 0x0000ffff, 0x00a01104: 0x00000800,
		0x00a02000: 0x00000001, 0x00a02004: 0x000000f8, 0x00a02014: 0x000000ff,
		0x00a02018: 0x000003ff, 0x00a02028: 0x000003ff, 0x00a020fc: 0x0202143b,
		// GPIO
		0x0209c004: 0x00000180, 0x020a8004: 0x00600000, 0x020a8008: 0x00200000,
		// UART2 (console)
		0x021e8080: 0x00000001, 0x021e8084: 0x00004027, 0x021e8088: 0x00000704,
		0x021e808c: 0x00008000, 0x021e8090: 0x00000a81, 0x021e8094: 0x00002040,
		0x021e8098: 0x00004008, 0x021e809c: 0x0000002b, 0x021e80a4: 0x0000000f,
		0x021e80a8: 0x000002b5, 0x021e80b0: 0x00013880, 0x021e80b4: 0x00000060,
		// GPT1
		0x02098000: 0x000002c1, 0x02098004: 0x00000000,
		// WDOG
		0x020bc000: 0x00000030, 0x020bc004: 0x00000010, 0x020c0000: 0x00000030,
		0x021e4000: 0x00000030,
		// uSDHC1/2
		0x02190024: 0xff8d0088, 0x02190028: 0x08800022, 0x0219002c: 0x008f0110,
		0x02190040: 0x07f3b407, 0x02190044: 0x08100810, 0x021900c0: 0x20007809,
		0x02194024: 0xff8d0088, 0x02194028: 0x08800024, 0x0219402c: 0x008f0110,
		0x02194040: 0x07f3b407, 0x02194044: 0x08100810, 0x021940c0: 0x20007809,
		// USB1
		0x02184000: 0xe461fa05, 0x02184100: 0x01000040, 0x02184104: 0x00010011,
		0x02184120: 0x00000001, 0x02184124: 0x00000188, 0x02184140: 0x00080001,
		0x02184184: 0x18000205, 0x021841a4: 0x00002f20, 0x021841a8: 0x0000000a,
		0x021841c0: 0x00800080, 0x021841c4: 0x00880088, 0x021841c8: 0x00880000,
		// USBPHY1
		0x020c9030: 0x0004c000, 0x020c9040: 0x00000140, 0x020c9080: 0x04030000,
		0x020ca030: 0xc0200000, 0x020ca080: 0x04030000,
		// DCP / RNGB
		0x02280000: 0x30800000, 0x02280010: 0x10000000, 0x02280020: 0x00000001,
		0x02280030: 0x00000404, 0x02280040: 0x00070001, 0x02280430: 0x02010000,
		0x02284000: 0x10000240, 0x02284008: 0x00000010, 0x0228400c: 0x00005230,
		// CAAM
		0x02140ff8: 0x0a160300, 0x02140ffc: 0x00000000, 0x02140600: 0x00012401,
	}}

	switch family {
	case "UL":
		b.regs[0x020c8260] = 0x00640001
	case "ULZ":
		b.regs[0x020c8260] = 0x00650001
		b.regs[0x021bc460] = 0x00000040
	default:
		b.regs[0x020c8260] = 0x00650001
	}

	return b
}

func (b *imx6ulSimBus) read32(addr uint32) uint32 {
	b.Lock()
	defer b.Unlock()

	t := time.Since(b.start)

	switch addr {
	case 0x02098024: // GPT1_CNT, 24 MHz
		return uint32(t.Nanoseconds() * 24 / 1000)
	case 0x020c8180: // TEMPMON: wobbling temperature count
		cnt := uint32(1393 + 3*math.Sin(t.Seconds()/4))
		return (b.regs[addr] &^ (0xfff << 8)) | cnt<<8
	case 0x020a8000, 0x020a8008: // GPIO4 IO21: blinking LED
		v := b.regs[0x020a8008] &^ (1 << 21)
		if int(t.Seconds())%2 == 0 {
			v |= 1 << 21
		}
		return v
	case 0x020cc050, 0x020cc054: // SNVS LP SRTC, 32768 Hz since epoch
		now := time.Now()
		ticks := uint64(now.Unix())<<15 | uint64(now.Nanosecond())*32768/1e9
		if addr == 0x020cc050 {
			return uint32(ticks>>32) & 0x7fff
		}
		return uint32(ticks)
	case 0x0218414c: // USB1 FRINDEX
		return uint32(t.Microseconds()/125) & 0x3fff
	case 0x02188204, 0x02188284:
		return uint32(t.Seconds() * 37)
	}

	return b.regs[addr]
}

func (b *imx6ulSimBus) ReadMMIO(addr uint64, width int) uint64 {
	v := b.read32(uint32(addr) &^ 3)

	switch width {
	case 16:
		return uint64(uint16(v >> (8 * (addr & 2))))
	case 8:
		return uint64(uint8(v >> (8 * (addr & 3))))
	}

	return uint64(v)
}

func (b *imx6ulSimBus) ReadIO(uint16, int) uint64 { return 0 }
func (b *imx6ulSimBus) ReadMSR(uint32) uint64     { return 0 }
func (b *imx6ulSimBus) CPUID(uint32, uint32) (eax, ebx, ecx, edx uint32) {
	return
}

func (b *imx6ulSimBus) ReadCPU(name string) (uint64, bool) {
	t := time.Since(b.start)
	cnt := uint64(t.Nanoseconds()) * 24 / 1000

	switch name {
	case "CPSR":
		return 0x6000015f, true
	case "MIDR":
		return 0x410fc075, true
	case "CTR":
		return 0x84448003, true
	case "MPIDR":
		return 0x80000000, true
	case "ID_PFR0":
		return 0x00001131, true
	case "ID_PFR1":
		return 0x00011011, true
	case "ID_MMFR0":
		return 0x10101105, true
	case "ID_ISAR0":
		return 0x02101110, true
	case "CLIDR":
		return 0x0a200023, true
	case "SCTLR":
		return 0x00c5187d, true
	case "ACTLR":
		return 0x00000040, true
	case "CPACR":
		return 0x00f00000, true
	case "NSACR":
		return 0x00000c00, true
	case "TTBR0":
		return 0x9c00406a, true
	case "DACR":
		return 0x55555555, true
	case "VBAR":
		return 0x9c000000, true
	case "CBAR":
		return 0x00a00000, true
	case "CNTFRQ":
		return 24000000, true
	case "CNTP_CTL":
		return 0x00000001, true
	case "CNTPCT_LO":
		return uint64(uint32(cnt)), true
	case "CNTPCT_HI":
		return cnt >> 32, true
	case "REVIDR", "ID_DFR0", "TTBR1", "TTBCR", "DFSR", "IFSR", "DFAR", "IFAR":
		return 0, true
	}

	return 0, false
}

func (b *imx6ulSimBus) Simulated() bool {
	return true
}

func (b *imx6ulSimBus) SoC() string { return "imx6ul" }

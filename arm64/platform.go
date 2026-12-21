// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package arm64 provides the register explorer database for
// AArch64 CPU registers (EL1 system registers, generic timer, PMU and
// GICv3 CPU interface).
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package arm64

import (
	"embed"
	"fmt"
	"strings"
	"time"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

var _ = explorer.Register(&explorer.Platform{
	Name:    "arm64",
	Title:   "AArch64",
	Arch:    "arm64",
	DB:      explorer.Sub(regsFS, "regs"),
	Bus:     hwBus,
	Detect:  arm64Detect,
	Need:    arm64Need,
	CPU:     arm64CPU,
	Summary: arm64Summary,
})

type arm64State struct {
	midr, pfr0, pfr1, dfr0, isar0, isar1, mmfr0 uint64
}

var arm64Parts = map[uint64]string{
	0xd03: "Cortex-A53", 0xd04: "Cortex-A35", 0xd05: "Cortex-A55", 0xd07: "Cortex-A57",
	0xd08: "Cortex-A72", 0xd09: "Cortex-A73", 0xd0a: "Cortex-A75", 0xd0b: "Cortex-A76",
	0xd0c: "Neoverse-N1", 0xd0d: "Cortex-A77", 0xd40: "Neoverse-V1", 0xd41: "Cortex-A78",
	0xd49: "Neoverse-N2", 0xd4f: "Neoverse-V2",
}

func arm64Detect(e *explorer.Explorer) {
	x := &arm64State{}
	e.State = x

	rd := func(n string) uint64 {
		v, _ := e.Bus().ReadCPU(n)
		return v
	}

	// ID registers are always accessible at EL1
	x.midr = rd("MIDR_EL1")
	x.pfr0 = rd("ID_AA64PFR0_EL1")
	x.pfr1 = rd("ID_AA64PFR1_EL1")
	x.dfr0 = rd("ID_AA64DFR0_EL1")
	x.isar0 = rd("ID_AA64ISAR0_EL1")
	x.isar1 = rd("ID_AA64ISAR1_EL1")
	x.mmfr0 = rd("ID_AA64MMFR0_EL1")

	impl := explorer.Bits64(x.midr, 24, 8)
	part := explorer.Bits64(x.midr, 4, 12)

	switch {
	case impl == 0x41 && arm64Parts[part] != "":
		e.Model = "Arm " + arm64Parts[part]
	case impl == 0 && part == 0:
		e.Model = "QEMU max CPU"
	default:
		e.Model = fmt.Sprintf("implementer %#x part %#x", impl, part)
	}

	e.Family = "AArch64"
	e.Revision = fmt.Sprintf("r%dp%d", explorer.Bits64(x.midr, 20, 4), explorer.Bits64(x.midr, 0, 4))

	if el, ok := e.Bus().ReadCPU("CurrentEL"); ok {
		e.Info = append(e.Info, fmt.Sprintf("EL%d", explorer.Bits64(el, 2, 2)))
	}
}

func arm64Need(e *explorer.Explorer, token string) bool {
	x := e.State.(*arm64State)

	switch token {
	case "gic":
		return explorer.Bits64(x.pfr0, 24, 4) != 0
	case "pmu":
		v := explorer.Bits64(x.dfr0, 8, 4)
		return v != 0 && v != 0xf
	case "fp":
		// FP/SIMD registers trap unless CPACR_EL1.FPEN allows EL1 access,
		// evaluated at each access.
		if explorer.Bits64(x.pfr0, 16, 4) == 0xf {
			return false
		}
		cpacr, ok := e.Bus().ReadCPU("CPACR_EL1")
		return ok && explorer.Bits64(cpacr, 20, 2) == 3
	}

	return false
}

func arm64CPU(e *explorer.Explorer) string {
	mpidr, ok := e.Bus().ReadCPU("MPIDR_EL1")

	if !ok {
		return ""
	}

	return fmt.Sprintf("core %d.%d", explorer.Bits64(mpidr, 8, 8), explorer.Bits64(mpidr, 0, 8))
}

func arm64Summary(s *explorer.Summarizer) {
	x := s.E.State.(*arm64State)

	s.Add("CPU", "Core", s.E.Model+" "+s.E.Revision, fmt.Sprintf("MIDR %#x", x.midr), "CPU.MIDR_EL1")

	if el, ok := s.R64("CPU", "CurrentEL"); ok {
		detail := ""
		if explorer.Bits64(x.pfr0, 8, 4) != 0 {
			detail = "EL2 implemented"
		}
		if explorer.Bits64(x.pfr0, 12, 4) != 0 {
			detail += ", EL3 implemented"
		}
		s.Add("CPU", "Exception level", fmt.Sprintf("EL%d", explorer.Bits64(el, 2, 2)), strings.TrimPrefix(detail, ", "), "CPU.CurrentEL")
	}

	s.Add("CPU", "Executing on", arm64CPU(s.E), "MPIDR_EL1 affinity", "CPU.MPIDR_EL1")

	if daif, ok := s.R64("CPU", "DAIF"); ok {
		masked := explorer.FlagList(daif, map[int]string{9: "D", 8: "A", 7: "I", 6: "F"}, []int{9, 8, 7, 6})
		s.Add("CPU", "Interrupt masks", explorer.OrNone(masked), "PSTATE.DAIF of the reading context", "CPU.DAIF")
	}

	var feat []string
	for _, f := range []struct {
		v    uint64
		lsb  int
		min  uint64
		name string
	}{
		{x.isar0, 4, 1, "AES"}, {x.isar0, 4, 2, "PMULL"}, {x.isar0, 12, 1, "SHA2"}, {x.isar0, 12, 2, "SHA512"},
		{x.isar0, 8, 1, "SHA1"}, {x.isar0, 32, 1, "SHA3"}, {x.isar0, 16, 1, "CRC32"}, {x.isar0, 20, 2, "LSE atomics"},
		{x.isar0, 44, 1, "DotProd"}, {x.isar0, 60, 1, "RNDR"}, {x.pfr0, 32, 1, "SVE"}, {x.pfr1, 0, 1, "BTI"},
		{x.pfr1, 8, 2, "MTE"}, {x.pfr1, 4, 1, "SSBS"}, {x.isar1, 4, 1, "PAuth"},
	} {
		if v := explorer.Bits64(f.v, f.lsb, 4); v >= f.min && v != 0xf {
			feat = append(feat, f.name)
		}
	}
	s.Add("CPU", "ISA extensions", fmt.Sprintf("%d notable", len(feat)), explorer.OrNone(feat), "CPU.ID_AA64ISAR0_EL1")

	parange := []string{"32-bit", "36-bit", "40-bit", "42-bit", "44-bit", "48-bit", "52-bit", "56-bit"}
	if pa := explorer.Bits64(x.mmfr0, 0, 4); pa < uint64(len(parange)) {
		s.Add("CPU", "Physical address range", parange[pa], "ID_AA64MMFR0_EL1.PARange", "CPU.ID_AA64MMFR0_EL1")
	}

	if sctlr, ok := s.R64("CPU", "SCTLR_EL1"); ok {
		s.Add("Memory", "MMU / caches", fmt.Sprintf("MMU %s, D$ %s, I$ %s", explorer.OnOff(sctlr&1 == 1), explorer.OnOff((sctlr>>2)&1 == 1), explorer.OnOff((sctlr>>12)&1 == 1)),
			"alignment checks "+explorer.OnOff((sctlr>>1)&1 == 1)+", WXN "+explorer.OnOff((sctlr>>19)&1 == 1), "CPU.SCTLR_EL1")
	}

	if tcr, ok := s.R64("CPU", "TCR_EL1"); ok {
		gran := map[uint64]string{0: "4 KB", 1: "64 KB", 2: "16 KB"}[explorer.Bits64(tcr, 14, 2)]
		ttbr0, _ := s.R64("CPU", "TTBR0_EL1")
		s.Add("Memory", "Translation (TTBR0)", fmt.Sprintf("%d-bit VA, %s granule", 64-explorer.Bits64(tcr, 0, 6), gran),
			fmt.Sprintf("tables at %#x", explorer.Bits64(ttbr0, 1, 47)<<1), "CPU.TCR_EL1")
	}

	if mair, ok := s.R64("CPU", "MAIR_EL1"); ok {
		var a []string
		for i := 0; i < 8; i++ {
			v := explorer.Bits64(mair, 8*i, 8)
			t := map[uint64]string{0x00: "nGnRnE", 0x04: "nGnRE", 0x08: "nGRE", 0x0c: "GRE", 0x44: "NC", 0xbb: "WT", 0xff: "WB", 0xee: "WB-RA"}[v]
			if t == "" {
				t = fmt.Sprintf("%#02x", v)
			}
			a = append(a, t)
		}
		s.Add("Memory", "MAIR attributes", strings.Join(a, " "), "Attr0 … Attr7", "CPU.MAIR_EL1")
	}

	frq, ok1 := s.R64("CPU", "CNTFRQ_EL0")
	cnt, ok2 := s.R64("CPU", "CNTPCT_EL0")

	if ok1 && ok2 && frq != 0 {
		up := time.Duration(float64(cnt) / float64(frq) * 1e9).Truncate(time.Second)
		detail := up.String() + " count since reset"
		if ctl, ok := s.R64("CPU", "CNTP_CTL_EL0"); ok {
			detail += ", physical timer " + map[bool]string{true: "enabled", false: "disabled"}[ctl&1 == 1]
		}
		s.Add("Timers", "Generic timer", explorer.MHz(float64(frq)), detail, "CPU.CNTPCT_EL0")
	}

	if pmcr, ok := s.R64("CPU", "PMCR_EL0"); ok {
		s.Add("Timers", "PMU", fmt.Sprintf("%d event counters", explorer.Bits64(pmcr, 11, 5)), "counters "+map[bool]string{true: "enabled", false: "disabled"}[pmcr&1 == 1], "CPU.PMCR_EL0")
	}

	if sre, ok := s.R64("CPU", "ICC_SRE_EL1"); ok {
		mode := "memory mapped (GICv2 compatible)"
		if sre&1 == 1 {
			mode = "system registers"
		}
		detail := ""
		if pmr, ok := s.R64("GIC_CPUIF", "ICC_PMR_EL1"); ok {
			en, _ := s.R64("GIC_CPUIF", "ICC_IGRPEN1_EL1")
			detail = fmt.Sprintf("PMR %#x, group 1 %s", pmr&0xff, map[bool]string{true: "enabled", false: "disabled"}[en&1 == 1])
		}
		s.Add("Interrupts", "GIC CPU interface", mode, detail, "CPU.ICC_SRE_EL1")
	}

	csv := []string{}
	if explorer.Bits64(x.pfr0, 60, 4) >= 1 {
		csv = append(csv, "Meltdown (CSV3)")
	}
	if explorer.Bits64(x.pfr0, 56, 4) >= 1 {
		csv = append(csv, "Spectre-BTB (CSV2)")
	}
	s.Add("Security", "Not affected by", explorer.OrNone(csv), "ID_AA64PFR0_EL1 CSV2/CSV3", "CPU.ID_AA64PFR0_EL1")
}

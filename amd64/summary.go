// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package amd64

import (
	"fmt"
	"strings"
	"time"

	"github.com/usbarmory/peek/explorer"
)

var memTypes = map[uint64]string{0: "UC", 1: "WC", 4: "WT", 5: "WP", 6: "WB", 7: "UC-"}

func x86Summary(s *explorer.Summarizer) {
	x := x86State(s.E)

	// CPU
	vendor := x.vendor
	if x.brand != "" {
		s.Add("CPU", "Processor", x.brand, fmt.Sprintf("%s, family %#x model %#x stepping %d", vendor, x.family, x.model, x.stepping), "CPUID.LEAF1_EAX")
	} else {
		s.Add("CPU", "Processor", vendor, fmt.Sprintf("family %#x model %#x stepping %d", x.family, x.model, x.stepping), "CPUID.LEAF1_EAX")
	}

	env := explorer.OrNone(s.E.Info)
	s.Add("CPU", "Environment", env, "", "CPUID.LEAF1_ECX")

	if ebx, ok := s.R("CPUID", "LEAF1_EBX"); ok {
		detail := "single logical processor per package"
		if bit(x.f1edx, 28) {
			detail = fmt.Sprintf("up to %d logical processor IDs per package", explorer.Bits(ebx, 16, 8))
		}
		s.Add("CPU", "Executing on", x86CPU(s.E), detail, "CPUID.LEAF1_EBX")
	}

	if cs, ok := s.R64("CPU", "CS"); ok {
		mode := "unknown"
		if efer, ok := s.R64("MSR", "IA32_EFER"); ok && (efer>>10)&1 == 1 {
			mode = "64-bit long mode"
		}
		s.Add("CPU", "Privilege", fmt.Sprintf("ring %d", cs&3), mode, "CPU.CS")
	}

	if fl, ok := s.R64("CPU", "RFLAGS"); ok {
		s.Add("CPU", "Interrupts (RFLAGS.IF)", map[bool]string{true: "enabled", false: "disabled"}[(fl>>9)&1 == 1],
			fmt.Sprintf("IOPL %d", (fl>>12)&3), "CPU.RFLAGS")
	}

	var isa []string
	for _, f := range []struct {
		v   uint32
		b   int
		txt string
	}{
		{x.f1ecx, 20, "SSE4.2"}, {x.f1ecx, 28, "AVX"}, {x.f7ebx, 5, "AVX2"}, {x.f1ecx, 12, "FMA"},
		{x.f7ebx, 16, "AVX-512F"}, {x.f7edx, 24, "AMX"}, {x.f1ecx, 25, "AES-NI"}, {x.f7ecx, 9, "VAES"},
		{x.f1ecx, 1, "PCLMULQDQ"}, {x.f7ebx, 29, "SHA"}, {x.f7ecx, 8, "GFNI"}, {x.f1ecx, 30, "RDRAND"},
		{x.f7ebx, 18, "RDSEED"}, {x.f7ebx, 8, "BMI2"}, {x.f7ebx, 19, "ADX"},
	} {
		if bit(f.v, f.b) {
			isa = append(isa, f.txt)
		}
	}
	s.Add("CPU", "ISA extensions", fmt.Sprintf("%d notable", len(isa)), explorer.OrNone(isa), "CPUID.LEAF7_EBX")

	if xcr0, ok := s.R64("CPU", "XCR0"); ok {
		comp := explorer.FlagList(xcr0, map[int]string{0: "x87", 1: "SSE", 2: "AVX", 3: "BNDREGS", 4: "BNDCSR",
			5: "opmask", 6: "ZMM_Hi256", 7: "Hi16_ZMM", 9: "PKRU", 17: "TILECFG", 18: "TILEDATA"},
			[]int{0, 1, 2, 3, 4, 5, 6, 7, 9, 17, 18})
		detail := ""
		if sz, ok := s.R("CPUID", "LEAFD0_EBX"); ok {
			detail = fmt.Sprintf("XSAVE area %d bytes", sz)
		}
		s.Add("CPU", "XSAVE state (XCR0)", strings.Join(comp, " "), detail, "CPU.XCR0")
	}

	if a, ok := s.R("CPUID", "EXT8_EAX"); ok {
		s.Add("CPU", "Address sizes", fmt.Sprintf("%d-bit physical, %d-bit linear", explorer.Bits(a, 0, 8), explorer.Bits(a, 8, 8)), "", "CPUID.EXT8_EAX")
	}

	// Memory
	cr0, ok0 := s.R64("CPU", "CR0")
	cr3, ok3 := s.R64("CPU", "CR3")
	cr4, ok4 := s.R64("CPU", "CR4")

	if ok0 && ok3 && ok4 {
		paging := "disabled"
		if (cr0>>31)&1 == 1 {
			paging = "4-level (48-bit linear)"
			if (cr4>>12)&1 == 1 {
				paging = "5-level (57-bit linear)"
			}
		}
		s.Add("Memory", "Paging", paging, fmt.Sprintf("page tables at %#x, PCID %s, global pages %s",
			cr3&0x000ffffffffff000, explorer.OnOff((cr4>>17)&1 == 1), explorer.OnOff((cr4>>7)&1 == 1)), "CPU.CR3")

		prot := []string{}
		if (cr0>>16)&1 == 1 {
			prot = append(prot, "WP")
		}
		if efer, ok := s.R64("MSR", "IA32_EFER"); ok && (efer>>11)&1 == 1 {
			prot = append(prot, "NX")
		}
		prot = append(prot, explorer.FlagList(cr4, map[int]string{20: "SMEP", 21: "SMAP", 11: "UMIP", 22: "PKE", 23: "CET", 24: "PKS"},
			[]int{20, 21, 11, 22, 23, 24})...)
		s.Add("Memory", "Protections", explorer.OrNone(prot), "CR0.WP, EFER.NXE, CR4", "CPU.CR4")

		cache := "enabled"
		if (cr0>>30)&1 == 1 {
			cache = "disabled (CR0.CD)"
		}
		s.Add("Memory", "Caches", cache, "", "CPU.CR0")
	}

	if def, ok := s.R64("MSR", "IA32_MTRR_DEF_TYPE"); ok {
		used := 0
		for i := 0; i < x.mtrrVar && i < 8; i++ {
			if m, ok := s.R64("MSR", fmt.Sprintf("IA32_MTRR_PHYSMASK%d", i)); ok && (m>>11)&1 == 1 {
				used++
			}
		}
		state := "disabled"
		if (def>>11)&1 == 1 {
			state = "enabled, default " + memTypes[def&0xff]
		}
		s.Add("Memory", "MTRRs", state, fmt.Sprintf("%d of %d variable ranges in use, fixed ranges %s", used, x.mtrrVar, explorer.OnOff((def>>10)&1 == 1)), "MSR.IA32_MTRR_DEF_TYPE")
	}

	if pat, ok := s.R64("MSR", "IA32_PAT"); ok {
		var e []string
		for i := 0; i < 8; i++ {
			t, ok := memTypes[(pat>>(8*i))&7]
			if !ok {
				t = "?"
			}
			e = append(e, t)
		}
		s.Add("Memory", "PAT", strings.Join(e, " "), "PA0 … PA7", "MSR.IA32_PAT")
	}

	// Timers
	x86Timers(s, x)

	// Interrupts
	if base, ok := s.R64("MSR", "IA32_APIC_BASE"); ok {
		mode := "disabled"
		switch {
		case (base>>11)&1 == 1 && (base>>10)&1 == 1:
			mode = "x2APIC"
		case (base>>11)&1 == 1:
			mode = "xAPIC"
		}
		periph := "LAPIC"
		if mode == "x2APIC" {
			periph = "X2APIC"
		}
		detail := fmt.Sprintf("base %#x, %s", base&0x000ffffffffff000, map[bool]string{true: "BSP", false: "AP"}[(base>>8)&1 == 1])
		if ver, ok := s.R(periph, "VERSION"); ok {
			detail += fmt.Sprintf(", version %#x, %d LVT entries", explorer.Bits(ver, 0, 8), explorer.Bits(ver, 16, 8)+1)
		}
		if svr, ok := s.R(periph, "SVR"); ok {
			detail += ", software " + map[bool]string{true: "enabled", false: "disabled"}[explorer.Bits(svr, 8, 1) == 1]
		}
		s.Add("Interrupts", "Local APIC", mode, detail, "MSR.IA32_APIC_BASE")

		if ppr, ok := s.R(periph, "PPR"); ok {
			pending := 0
			for i := 0; i < 8; i++ {
				if irr, ok := s.R(periph, fmt.Sprintf("IRR%d", i)); ok {
					for ; irr != 0; irr &= irr - 1 {
						pending++
					}
				}
			}
			s.Add("Interrupts", "Priority / pending", fmt.Sprintf("PPR %#x", ppr), fmt.Sprintf("%d vectors pending in IRR", pending), periph+".PPR")
		}
	}

	m, ok1 := s.R("PIC_MASTER", "IMR")
	sl, ok2 := s.R("PIC_SLAVE", "IMR")
	if ok1 && ok2 {
		st := "absent or fully masked"
		if m != 0xff || sl != 0xff {
			st = fmt.Sprintf("IMR %#02x / %#02x", m, sl)
		}
		s.Add("Interrupts", "Legacy 8259 PIC", st, "", "PIC_MASTER.IMR")
	}

	// Security
	if ac, ok := s.R64("MSR", "IA32_ARCH_CAPABILITIES"); ok {
		immune := explorer.FlagList(ac, map[int]string{0: "Meltdown", 4: "SSB", 5: "MDS", 8: "TAA", 20: "BHI", 24: "PBRSB", 26: "GDS", 27: "RFDS"},
			[]int{0, 4, 5, 8, 20, 24, 26, 27})
		eibrs := "no"
		if ac&2 == 2 {
			eibrs = "yes"
		}
		s.Add("Security", "Not affected by", explorer.OrNone(immune), "enhanced IBRS: "+eibrs, "MSR.IA32_ARCH_CAPABILITIES")
	} else if bit(x.f1ecx, 31) || x.vendor != "" {
		s.Add("Security", "Not affected by", "unknown", "IA32_ARCH_CAPABILITIES not enumerated", "CPUID.LEAF7_EDX")
	}

	if sc, ok := s.R64("MSR", "IA32_SPEC_CTRL"); ok {
		act := explorer.FlagList(sc, map[int]string{0: "IBRS", 1: "STIBP", 2: "SSBD", 7: "PSFD", 10: "BHI_DIS_S"}, []int{0, 1, 2, 7, 10})
		s.Add("Security", "Speculation controls", explorer.OrNone(act), "IA32_SPEC_CTRL", "MSR.IA32_SPEC_CTRL")
	}

	if bit(x.f7edx, 10) {
		s.Add("Security", "MDS buffer clearing", "VERW clears buffers", "CPUID.7 EDX MD_CLEAR", "CPUID.LEAF7_EDX")
	}

	if st, ok := s.R64("MSR", "AMD_SEV_STATUS"); ok {
		act := explorer.FlagList(st, map[int]string{0: "SEV", 1: "SEV-ES", 2: "SEV-SNP"}, []int{0, 1, 2})
		s.Add("Security", "Memory encryption", explorer.OrNone(act), "AMD SEV_STATUS", "MSR.AMD_SEV_STATUS")
	}

	if fc, ok := s.R64("MSR", "IA32_FEATURE_CONTROL"); ok {
		s.Add("Security", "Feature control", map[bool]string{true: "locked", false: "unlocked"}[fc&1 == 1],
			"VMX outside SMX "+explorer.OnOff((fc>>2)&1 == 1), "MSR.IA32_FEATURE_CONTROL")
	}

	// I/O
	for _, port := range []string{"COM1", "COM2"} {
		lcr, ok := s.R(port, "LCR")
		if !ok || lcr == 0xff {
			continue
		}
		parity := "N"
		if explorer.Bits(lcr, 3, 1) == 1 {
			parity = map[uint32]string{0: "O", 1: "E"}[explorer.Bits(lcr, 4, 1)]
		}
		stop := "1"
		if explorer.Bits(lcr, 2, 1) == 1 {
			stop = "2"
		}
		detail := ""
		if explorer.Bits(lcr, 7, 1) == 1 {
			detail = "divisor latch selected"
		}
		if mcr, ok := s.R(port, "MCR"); ok && explorer.Bits(mcr, 4, 1) == 1 {
			detail = "loopback mode"
		}
		s.Add("I/O", port, fmt.Sprintf("%d%s%s", 5+explorer.Bits(lcr, 0, 2), parity, stop), detail, port+".LCR")
	}
}

func x86TSCFreq(s *explorer.Summarizer, x *x86) (hz float64, src string) {
	if khz, ok := s.R("CPUID", "HYP_TSC_KHZ"); ok && khz != 0 {
		return float64(khz) * 1e3, "hypervisor CPUID 0x40000010"
	}

	den, ok1 := s.R("CPUID", "LEAF15_EAX")
	num, ok2 := s.R("CPUID", "LEAF15_EBX")
	crystal, ok3 := s.R("CPUID", "LEAF15_ECX")

	if ok1 && ok2 && ok3 && den != 0 && num != 0 && crystal != 0 {
		return float64(crystal) * float64(num) / float64(den), "CPUID 0x15"
	}

	if base, ok := s.R("CPUID", "LEAF16_EAX"); ok && base != 0 {
		return float64(base) * 1e6, "CPUID 0x16 base frequency"
	}

	return 0, ""
}

func x86Timers(s *explorer.Summarizer, x *x86) {
	tsc, ok := s.R64("CPU", "TSC")

	if !ok {
		tsc, ok = s.R64("MSR", "IA32_TIME_STAMP_COUNTER")
	}

	if ok {
		hz, src := x86TSCFreq(s, x)
		inv := "not invariant"
		if bit(x.e7edx, 8) {
			inv = "invariant"
		}
		if hz > 0 {
			up := time.Duration(float64(tsc) / hz * 1e9).Truncate(time.Second)
			s.Add("Timers", "TSC", explorer.MHz(hz), fmt.Sprintf("%s count since reset, %s, from %s", up, inv, src), "CPU.TSC")
		} else {
			s.Add("Timers", "TSC", fmt.Sprintf("%d", tsc), inv+", frequency not enumerated", "CPU.TSC")
		}
	}

	for _, periph := range []string{"LAPIC", "X2APIC"} {
		lvt, ok1 := s.R(periph, "LVT_TIMER")
		dcr, ok2 := s.R(periph, "TIMER_DCR")
		ccr, ok3 := s.R(periph, "TIMER_CCR")
		if !(ok1 && ok2 && ok3) {
			continue
		}
		mode := []string{"one-shot", "periodic", "TSC-deadline", "reserved"}[explorer.Bits(lvt, 17, 2)]
		if explorer.Bits(lvt, 16, 1) == 1 {
			mode += ", masked"
		}
		div := map[uint32]string{0: "/2", 1: "/4", 2: "/8", 3: "/16", 8: "/32", 9: "/64", 10: "/128", 11: "/1"}[explorer.Bits(dcr, 0, 4)&0xb]
		s.Add("Timers", "Local APIC timer", mode, fmt.Sprintf("vector %d, divide %s, current count %d", explorer.Bits(lvt, 0, 8), div, ccr), periph+".LVT_TIMER")
	}

	if gcap, ok := s.R64("HPET", "GCAP_ID"); ok {
		period := float64(gcap >> 32)
		detail := fmt.Sprintf("%d timers, vendor %#04x", explorer.Bits64(gcap, 8, 5)+1, explorer.Bits64(gcap, 16, 16))
		val := "present"
		if period > 0 {
			val = explorer.MHz(1e15 / period)
		}
		if conf, ok := s.R64("HPET", "GEN_CONF"); ok {
			if conf&1 == 1 {
				val += ", running"
			} else {
				val += ", halted"
			}
		}
		if cnt, ok := s.R64("HPET", "MAIN_COUNTER"); ok && period > 0 {
			detail += fmt.Sprintf(", counter %s", time.Duration(float64(cnt)*period/1e6).Truncate(time.Millisecond))
		}
		s.Add("Timers", "HPET", val, detail, "HPET.GCAP_ID")
	}

	for _, r := range []string{"KVM_SYSTEM_TIME_NEW", "KVM_SYSTEM_TIME"} {
		if v, ok := s.R64("MSR", r); ok {
			st := "not enabled"
			if v&1 == 1 {
				st = "enabled"
			}
			s.Add("Timers", "kvmclock", st, fmt.Sprintf("pvclock at %#x (%s)", v&^1, r), "MSR."+r)
			break
		}
	}
}

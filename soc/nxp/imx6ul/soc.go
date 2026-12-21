// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package imx6ul provides the register explorer database for
// NXP i.MX6UL, i.MX6ULL and i.MX6ULZ SoC registers.
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package imx6ul

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/internal/database"
	"github.com/usbarmory/peek/soc/nxp"
)

//go:embed regs/*.regs
var regsFS embed.FS

// SoC silicon version register and OTP shadow register used for model
// detection.
const (
	usbAnalogDIGPROG = 0x020c8260
	ocotpCFG5        = 0x021bc460
	ocotpGate        = database.CCMCCGR0 + 2*4 // CCGR2
	ocotpGateMask    = 3 << 12                 // CG6
)

// SoC families as reported by DIGPROG.
const (
	familyUL  = 0x64
	familyULL = 0x65
)

const oscHz = 24e6

var _ = explorer.RegisterSoC(&explorer.SoC{
	Name:   "imx6ul",
	Title:  "i.MX6UL",
	Arch:   "arm",
	Tags:   []string{"usbarmory", "mx6ullevk", "imx6ul"},
	DB:     []fs.FS{nxp.DB, explorer.Sub(regsFS, "regs")},
	Detect: imx6ulDetect,
	Allow: func(e *explorer.Explorer, p *database.Peripheral) (bool, string) {
		if e.Family == "" && (len(p.Registers) == 0 || p.Registers[0].Space != database.SpaceCP) {
			return false, "unrecognized SoC, memory mapped access disabled"
		}
		return true, ""
	},
	Summary: func(s *explorer.Summarizer) {
		is := &imx6ulSummary{s}
		is.clocks()
		is.power()
		is.system()
		is.security()
		is.io()
	},
})

func imx6ulDetect(e *explorer.Explorer) {
	sv := uint32(e.Bus().ReadMMIO(usbAnalogDIGPROG, 32))

	fam := (sv >> 16) & 0xff
	major := (sv >> 8) & 0xff
	minor := sv & 0xff

	e.Revision = fmt.Sprintf("%d.%d", major+1, minor)
	// TamaGo considers a zero revision as an emulated target (e.g. QEMU)
	e.Native = major != 0 || minor != 0

	switch fam {
	case familyUL:
		e.Family, e.Model = "UL", "i.MX6UL"
	case familyULL:
		// i.MX6ULZ is identified from fuses, which requires the OCOTP
		// clock (as done by imx6ul.Model() in TamaGo).
		if !e.Native || e.Bus().ReadMMIO(ocotpGate, 32)&ocotpGateMask == 0 {
			e.Family, e.Model, e.Ambiguous = "ULL", "i.MX6ULL/ULZ", true
		} else if (e.Bus().ReadMMIO(ocotpCFG5, 32)>>6)&1 == 1 {
			e.Family, e.Model = "ULZ", "i.MX6ULZ"
		} else {
			e.Family, e.Model = "ULL", "i.MX6ULL"
		}
	default:
		e.Family, e.Model = "", fmt.Sprintf("unknown (DIGPROG %#08x)", sv)
	}
}

type imx6ulSummary struct {
	*explorer.Summarizer
}

// pll returns the output of a CCM_ANALOG PLL given its register and nominal
// multiplier.
func pll(v uint32, freq float64, powerBit int, powerActiveHigh bool) float64 {
	powered := explorer.Bits(v, powerBit, 1) == 1

	if !powerActiveHigh {
		powered = !powered
	}

	if explorer.Bits(v, 16, 1) == 1 { // BYPASS
		return oscHz
	}

	if !powered || explorer.Bits(v, 13, 1) == 0 { // ENABLE
		return 0
	}

	return freq
}

func pfd(v uint32, n int, parent float64) float64 {
	frac := explorer.Bits(v, 8*n, 6)

	if explorer.Bits(v, 8*n+7, 1) == 1 || frac == 0 || parent == 0 {
		return 0
	}

	return parent * 18 / float64(frac)
}

func (s *imx6ulSummary) clocks() {
	pllArm, ok1 := s.R("CCM_ANALOG", "PLL_ARM")
	pllSys, ok2 := s.R("CCM_ANALOG", "PLL_SYS")
	pllUSB1, ok3 := s.R("CCM_ANALOG", "PLL_USB1")
	pfd528, ok4 := s.R("CCM_ANALOG", "PFD_528")
	pfd480, ok5 := s.R("CCM_ANALOG", "PFD_480")

	if !(ok1 && ok2 && ok3 && ok4 && ok5) {
		return
	}

	pll1 := pll(pllArm, oscHz*float64(explorer.Bits(pllArm, 0, 7))/2, 12, false)
	pll2 := pll(pllSys, map[uint32]float64{0: 480e6, 1: 528e6}[explorer.Bits(pllSys, 0, 1)], 12, false)
	pll3 := pll(pllUSB1, map[uint32]float64{0: 480e6, 1: 528e6}[explorer.Bits(pllUSB1, 0, 2)], 12, true)

	lock := func(v uint32) string {
		if explorer.Bits(v, 31, 1) == 1 {
			return "locked"
		}
		return "not locked"
	}

	s.Add("Clocks", "PLL1 (ARM)", explorer.MHz(pll1), lock(pllArm), "CCM_ANALOG.PLL_ARM")
	s.Add("Clocks", "PLL2 (System)", explorer.MHz(pll2), lock(pllSys), "CCM_ANALOG.PLL_SYS")
	s.Add("Clocks", "PLL3 (USB1)", explorer.MHz(pll3), lock(pllUSB1), "CCM_ANALOG.PLL_USB1")

	var p2 [4]float64
	var p3 [4]float64
	var d2, d3 []string

	for i := 0; i < 4; i++ {
		p2[i] = pfd(pfd528, i, pll2)
		p3[i] = pfd(pfd480, i, pll3)
		d2 = append(d2, fmt.Sprintf("PFD%d %s", i, explorer.MHz(p2[i])))
		d3 = append(d3, fmt.Sprintf("PFD%d %s", i, explorer.MHz(p3[i])))
	}

	s.Add("Clocks", "PLL2 PFDs", explorer.MHz(p2[2])+" (PFD2)", strings.Join(d2, ", "), "CCM_ANALOG.PFD_528")
	s.Add("Clocks", "PLL3 PFDs", explorer.MHz(p3[0])+" (PFD0)", strings.Join(d3, ", "), "CCM_ANALOG.PFD_480")

	ccsr, ok1 := s.R("CCM", "CCSR")
	cacrr, ok2 := s.R("CCM", "CACRR")
	cbcdr, ok3 := s.R("CCM", "CBCDR")
	cbcmr, ok4 := s.R("CCM", "CBCMR")
	cscmr1, ok5 := s.R("CCM", "CSCMR1")
	cscdr1, ok6 := s.R("CCM", "CSCDR1")
	cscdr2, ok7 := s.R("CCM", "CSCDR2")

	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) {
		return
	}

	armSrc := pll1
	if explorer.Bits(ccsr, 2, 1) == 1 { // PLL1_SW_CLK_SEL: step_clk
		armSrc = oscHz
		if explorer.Bits(ccsr, 8, 1) == 1 { // secondary clock
			armSrc = p2[2]
			if explorer.Bits(ccsr, 3, 1) == 1 {
				armSrc = pll2
			}
		}
	}

	arm := armSrc / float64(explorer.Bits(cacrr, 0, 3)+1)
	s.Add("Clocks", "ARM core", explorer.MHz(arm), fmt.Sprintf("pll1_sw_clk / %d", explorer.Bits(cacrr, 0, 3)+1), "CCM.CACRR")

	var periph float64
	if explorer.Bits(cbcdr, 25, 1) == 0 {
		switch explorer.Bits(cbcmr, 18, 2) {
		case 0:
			periph = pll2
		case 1:
			periph = p2[2]
		case 2:
			periph = p2[0]
		case 3:
			periph = arm
		}
	} else {
		switch explorer.Bits(cbcmr, 12, 2) {
		case 0:
			periph = pll3
		case 1:
			periph = oscHz
		case 2:
			periph = pll2
		}
		periph /= float64(explorer.Bits(cbcdr, 27, 3) + 1)
	}

	ahb := periph / float64(explorer.Bits(cbcdr, 10, 3)+1)
	ipg := ahb / float64(explorer.Bits(cbcdr, 8, 2)+1)

	s.Add("Clocks", "AHB", explorer.MHz(ahb), fmt.Sprintf("periph_clk %s / %d", explorer.MHz(periph), explorer.Bits(cbcdr, 10, 3)+1), "CCM.CBCDR")
	s.Add("Clocks", "IPG", explorer.MHz(ipg), fmt.Sprintf("AHB / %d", explorer.Bits(cbcdr, 8, 2)+1), "CCM.CBCDR")

	per := ipg
	if explorer.Bits(cscmr1, 6, 1) == 1 {
		per = oscHz
	}
	per /= float64(explorer.Bits(cscmr1, 0, 6) + 1)
	s.Add("Clocks", "PERCLK (GPT/EPIT/I2C)", explorer.MHz(per), "", "CCM.CSCMR1")

	uart := pll3 / 6
	if explorer.Bits(cscdr1, 6, 1) == 1 {
		uart = oscHz
	}
	uart /= float64(explorer.Bits(cscdr1, 0, 6) + 1)
	s.Add("Clocks", "UART root", explorer.MHz(uart), "", "CCM.CSCDR1")

	ecspi := pll3 / 8
	if explorer.Bits(cscdr2, 18, 1) == 1 {
		ecspi = oscHz
	}
	ecspi /= float64(explorer.Bits(cscdr2, 19, 6) + 1)
	s.Add("Clocks", "ECSPI root", explorer.MHz(ecspi), "", "CCM.CSCDR2")

	for i, sel := range []int{16, 17} {
		src := p2[2]
		if explorer.Bits(cscmr1, sel, 1) == 1 {
			src = p2[0]
		}
		podf := []int{11, 16}[i]
		s.Add("Clocks", fmt.Sprintf("uSDHC%d root", i+1), explorer.MHz(src/float64(explorer.Bits(cscdr1, podf, 3)+1)), "", "CCM.CSCDR1")
	}

	// clock gates overview
	on, total := 0, 0
	for n := 0; n <= 6; n++ {
		if v, ok := s.R("CCM", fmt.Sprintf("CCGR%d", n)); ok {
			for g := 0; g < 16; g++ {
				total++
				if explorer.Bits(v, 2*g, 2) != 0 {
					on++
				}
			}
		}
	}
	s.Add("Clocks", "Clock gates", fmt.Sprintf("%d / %d enabled", on, total), "CCM_CCGR0..6", "CCM.CCGR0")
}

func (s *imx6ulSummary) power() {
	if v, ok := s.R("PMU", "REG_CORE"); ok {
		volt := func(t uint32) string {
			switch t {
			case 0:
				return "power gated"
			case 31:
				return "bypass (FET on)"
			}
			return fmt.Sprintf("%.3f V", 0.7+0.025*float64(t))
		}
		s.Add("Power", "VDD_ARM (LDO_ARM)", volt(explorer.Bits(v, 0, 5)), "target", "PMU.REG_CORE")
		s.Add("Power", "VDD_SOC (LDO_SOC)", volt(explorer.Bits(v, 18, 5)), "target", "PMU.REG_CORE")
	}

	cal, ok1 := s.R("OCOTP", "ANA1")
	t0, ok2 := s.R("TEMPMON", "TEMPSENSE0")

	if ok1 && ok2 {
		hotTemp := float64(explorer.Bits(cal, 0, 8))
		hotCount := float64(explorer.Bits(cal, 8, 12))
		roomCount := float64(explorer.Bits(cal, 20, 12))
		cnt := float64(explorer.Bits(t0, 8, 12))

		if roomCount != hotCount && cnt != 0 {
			temp := hotTemp - (cnt-hotCount)*((hotTemp-25)/(roomCount-hotCount))
			state := "last measurement"
			if explorer.Bits(t0, 2, 1) == 0 {
				state = "measurement not finished"
			}
			s.Add("Power", "Die temperature", fmt.Sprintf("%.1f °C", temp),
				fmt.Sprintf("%s, TEMP_CNT %d (no measurement is triggered)", state, int(cnt)), "TEMPMON.TEMPSENSE0")
		}
	}
}

func (s *imx6ulSummary) system() {
	if sbmr2, ok := s.R("SRC", "SBMR2"); ok {
		bmod := []string{"boot from fuses", "serial downloader", "internal boot", "reserved"}[explorer.Bits(sbmr2, 24, 2)]
		sec := []string{"Open (FAB)", "Open", "Closed", "Closed"}[explorer.Bits(sbmr2, 0, 2)]
		s.Add("System", "Boot mode", bmod, "SEC_CONFIG: "+sec, "SRC.SBMR2")
	}

	if srsr, ok := s.R("SRC", "SRSR"); ok {
		causes := []struct {
			bit  int
			name string
		}{{0, "power-on"}, {2, "CSU"}, {3, "user reset"}, {4, "watchdog"}, {5, "JTAG"},
			{6, "JTAG SW"}, {7, "WDOG3"}, {8, "thermal"}}
		var c []string
		for _, r := range causes {
			if explorer.Bits(srsr, r.bit, 1) == 1 {
				c = append(c, r.name)
			}
		}
		if len(c) == 0 {
			c = []string{"none latched"}
		}
		s.Add("System", "Reset cause", strings.Join(c, ", "), fmt.Sprintf("SRSR %#x", srsr), "SRC.SRSR")
	}

	if mdctl, ok := s.R("MMDC", "MDCTL"); ok && explorer.Bits(mdctl, 31, 1) == 1 {
		row := explorer.Bits(mdctl, 24, 3) + 11
		col := map[uint32]uint32{0: 9, 1: 10, 2: 11, 3: 8, 4: 12}[explorer.Bits(mdctl, 20, 3)]
		width := map[uint32]uint32{0: 16, 1: 32}[explorer.Bits(mdctl, 16, 2)]
		banks := uint32(8)
		ddr := "DDR3"
		if misc, ok := s.R("MMDC", "MDMISC"); ok {
			if explorer.Bits(misc, 5, 1) == 1 {
				banks = 4
			}
			if explorer.Bits(misc, 3, 2) == 1 {
				ddr = "LPDDR2"
			}
		}
		size := (uint64(1) << (row + col)) * uint64(banks) * uint64(width/8)
		s.Add("System", "DRAM (CS0)", fmt.Sprintf("%d MB %s", size>>20, ddr),
			fmt.Sprintf("%d-bit, %d rows / %d cols bits, %d banks", width, row, col, banks), "MMDC.MDCTL")
	}

	lo, ok1 := s.R("OCOTP", "CFG0")
	hi, ok2 := s.R("OCOTP", "CFG1")

	if ok1 && ok2 {
		s.Add("System", "Unique ID", fmt.Sprintf("%08X%08X", hi, lo), "OCOTP CFG1:CFG0", "OCOTP.CFG0")
	}

	if cfg3, ok := s.R("OCOTP", "CFG3"); ok {
		// OCOTP_CFG3[17:16], 2'b00 is reserved (Linux imx6q-cpufreq.c)
		grade := []string{"reserved", "528 MHz", "792 MHz", "900 MHz"}[explorer.Bits(cfg3, 16, 2)]
		if s.E.Family == "UL" {
			grade = []string{"reserved", "528 MHz", "696 MHz", "reserved"}[explorer.Bits(cfg3, 16, 2)]
		}
		s.Add("System", "Speed grade", grade, "OCOTP CFG3 fuse", "OCOTP.CFG3")
	}

	if mem0, ok := s.R("OCOTP", "MEM0"); ok {
		// Linux imx_thermal.c, U-Boot mach-imx/cpu.c
		grades := []string{"Commercial (0..95 °C)", "Extended commercial (-20..105 °C)",
			"Industrial (-40..105 °C)", "Automotive (-40..125 °C)"}
		s.Add("System", "Temperature grade", grades[explorer.Bits(mem0, 6, 2)], "OCOTP MEM0[7:6]", "OCOTP.MEM0")
	}
}

func (s *imx6ulSummary) security() {
	if hpsr, ok := s.R("SNVS", "HPSR"); ok {
		states := map[uint32]string{0: "Init", 1: "Hard Fail", 3: "Soft Fail", 8: "Init Intermediate",
			9: "Check", 11: "Non-Secure", 13: "Trusted", 15: "Secure"}
		st, ok := states[explorer.Bits(hpsr, 8, 4)]
		if !ok {
			st = fmt.Sprintf("%#x", explorer.Bits(hpsr, 8, 4))
		}
		otpmk := "programmed"
		if explorer.Bits(hpsr, 27, 1) == 1 {
			otpmk = "zero"
		}
		s.Add("Security", "SNVS SSM state", st, "OTPMK "+otpmk, "SNVS.HPSR")
	}

	if lpsr, ok := s.R("SNVS", "LPSR"); ok {
		var t []string
		for _, d := range []struct {
			bit  int
			name string
		}{{3, "power glitch"}, {4, "clock"}, {5, "temperature"}, {6, "voltage"}, {9, "external 1"}} {
			if explorer.Bits(lpsr, d.bit, 1) == 1 {
				t = append(t, d.name)
			}
		}
		if len(t) == 0 {
			t = []string{"none"}
		}
		s.Add("Security", "Tamper events", strings.Join(t, ", "), fmt.Sprintf("LPSR %#08x", lpsr), "SNVS.LPSR")
	}

	mr, ok1 := s.R("SNVS", "LPSRTCMR")
	lr, ok2 := s.R("SNVS", "LPSRTCLR")
	lpcr, ok3 := s.R("SNVS", "LPCR")

	if ok1 && ok2 && ok3 {
		ticks := uint64(mr&0x7fff)<<32 | uint64(lr)
		secs := int64(ticks >> 15)
		state := "running"
		if explorer.Bits(lpcr, 0, 1) == 0 {
			state = "stopped"
		}
		s.Add("Security", "SNVS secure RTC", time.Unix(secs, 0).UTC().Format("2006-01-02 15:04:05 UTC"),
			fmt.Sprintf("%s, %d s", state, secs), "SNVS.LPSRTCLR")
	}

	if v, ok := s.R("OCOTP", "SRK0"); ok {
		srk := "not programmed"
		if v != 0 {
			srk = "programmed"
		}
		lock := ""
		if l, ok := s.R("OCOTP", "LOCK"); ok && explorer.Bits(l, 14, 1) == 1 {
			lock = " (locked)"
		}
		s.Add("Security", "HAB SRK hash", srk+lock, "OCOTP SRK0..7", "OCOTP.SRK0")
	}

	if gpr9, ok := s.R("IOMUXC_GPR", "GPR9"); ok {
		tz := "bypassed"
		if explorer.Bits(gpr9, 0, 1) == 1 {
			tz = "enabled"
			if conf, ok := s.R("TZASC", "CONFIGURATION"); ok {
				tz += fmt.Sprintf(", %d regions", explorer.Bits(conf, 0, 4)+1)
			}
		}
		s.Add("Security", "TZASC", tz, "IOMUXC_GPR9 TZASC1_BYP", "IOMUXC_GPR.GPR9")
	}
}

func (s *imx6ulSummary) io() {
	for _, n := range []int{1, 2} {
		name := fmt.Sprintf("USB%d", n)
		mode, ok1 := s.R(name, "USBMODE")
		portsc, ok2 := s.R(name, "PORTSC1")
		if !ok1 || !ok2 {
			continue
		}
		m := []string{"idle", "reserved", "device", "host"}[explorer.Bits(mode, 0, 2)]
		link := "not connected"
		if explorer.Bits(portsc, 0, 1) == 1 {
			link = []string{"full speed", "low speed", "high speed", "?"}[explorer.Bits(portsc, 26, 2)]
			if explorer.Bits(portsc, 7, 1) == 1 {
				link += ", suspended"
			}
		}
		if addr, ok := s.R(name, "DEVICEADDR"); ok && explorer.Bits(mode, 0, 2) == 2 {
			link += fmt.Sprintf(", address %d", explorer.Bits(addr, 25, 7))
		}
		s.Add("I/O", name, m, link, name+".PORTSC1")
	}

	for _, n := range []int{1, 2} {
		name := fmt.Sprintf("USDHC%d", n)
		ps, ok1 := s.R(name, "PRES_STATE")
		pc, ok2 := s.R(name, "PROT_CTRL")
		if !ok1 || !ok2 {
			continue
		}
		card := "no card"
		if explorer.Bits(ps, 16, 1) == 1 {
			card = "card inserted"
		}
		width := []string{"1-bit", "4-bit", "8-bit", "?"}[explorer.Bits(pc, 1, 2)]
		s.Add("I/O", name, card, width+" bus", name+".PRES_STATE")
	}

	for n := 1; n <= 8; n++ {
		name := fmt.Sprintf("UART%d", n)
		ucr1, ok1 := s.R(name, "UCR1")
		ucr2, ok2 := s.R(name, "UCR2")
		if !ok1 || !ok2 || explorer.Bits(ucr1, 0, 1) == 0 {
			continue
		}
		cfg := fmt.Sprintf("%d%s%d", 7+explorer.Bits(ucr2, 5, 1), map[bool]string{false: "N", true: map[uint32]string{0: "E", 1: "O"}[explorer.Bits(ucr2, 7, 1)]}[explorer.Bits(ucr2, 8, 1) == 1], 1+explorer.Bits(ucr2, 6, 1))
		detail := cfg
		ubir, ok3 := s.R(name, "UBIR")
		ubmr, ok4 := s.R(name, "UBMR")
		ufcr, ok5 := s.R(name, "UFCR")
		cscdr1, ok6 := s.R("CCM", "CSCDR1")
		pllUSB1, ok7 := s.R("CCM_ANALOG", "PLL_USB1")
		if ok3 && ok4 && ok5 && ok6 && ok7 {
			ref := pll(pllUSB1, 480e6, 12, true) / 6
			if explorer.Bits(cscdr1, 6, 1) == 1 {
				ref = oscHz
			}
			ref /= float64(explorer.Bits(cscdr1, 0, 6) + 1)
			rfdiv := []float64{6, 5, 4, 3, 2, 1, 7, 1}[explorer.Bits(ufcr, 7, 3)]
			baud := ref / rfdiv / (16 * float64(ubmr+1) / float64(ubir+1))
			detail = fmt.Sprintf("%.0f baud %s", baud, cfg)
		}
		state := []string{"TX off", "TX on"}[explorer.Bits(ucr2, 2, 1)] + " / " + []string{"RX off", "RX on"}[explorer.Bits(ucr2, 1, 1)]
		s.Add("I/O", name, state, detail, name+".UCR1")
	}

	for n := 1; n <= 3; n++ {
		name := fmt.Sprintf("WDOG%d", n)
		wcr, ok := s.R(name, "WCR")
		if !ok {
			continue
		}
		st := "disabled"
		if explorer.Bits(wcr, 2, 1) == 1 {
			st = fmt.Sprintf("enabled, %.1f s timeout", 0.5*float64(explorer.Bits(wcr, 8, 8)+1))
		}
		pd := ""
		if wmcr, ok := s.R(name, "WMCR"); ok && explorer.Bits(wmcr, 0, 1) == 1 {
			pd = "power-down counter active"
		}
		s.Add("I/O", name, st, pd, name+".WCR")
	}
}

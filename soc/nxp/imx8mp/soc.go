// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package imx8mp provides the register explorer database for
// NXP i.MX8M Plus SoC registers.
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package imx8mp

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/soc/nxp"
)

//go:embed regs/*.regs
var regsFS embed.FS

const imx8mpDIGPROG = 0x30360800

var _ = explorer.RegisterSoC(&explorer.SoC{
	Name:  "imx8mp",
	Title: "i.MX8M Plus",
	Arch:  "arm64",
	Tags:  []string{"imx8mpevk", "imx8mp"},
	DB:    []fs.FS{nxp.DB, explorer.Sub(regsFS, "regs")},
	Detect: func(e *explorer.Explorer) {
		// ANAMIX is always clocked
		sv := e.Bus().ReadMMIO(imx8mpDIGPROG, 32)
		name := map[uint64]string{0x82: "i.MX8M Plus", 0x81: "i.MX8M Nano", 0x83: "i.MX8M Mini", 0x86: "i.MX8M Quad"}[explorer.Bits64(sv, 16, 8)]

		if name == "" {
			name = fmt.Sprintf("i.MX8M (DIGPROG %#x)", sv)
		}

		cpu := e.Model
		e.Model = name
		e.Family = "i.MX8M"
		e.Revision = fmt.Sprintf("DIGPROG %#x, %s %s", sv, cpu, e.Revision)

		// TamaGo considers a zero revision as an emulated target
		e.Native = sv&0xffff != 0
	},
	Summary: imx8mpSummary,
})

func imx8mpSummary(s *explorer.Summarizer) {
	if ctlr, ok := s.R("GICD", "GICD_CTLR"); ok {
		typer, _ := s.R("GICD", "GICD_TYPER")
		groups := explorer.FlagList(uint64(ctlr), map[int]string{0: "group 0", 1: "group 1 NS", 2: "group 1 S"}, []int{0, 1, 2})
		enabled := 0
		for i := 0; i < 6; i++ {
			if v, ok := s.R("GICD", fmt.Sprintf("GICD_ISENABLER%d", i)); ok {
				for ; v != 0; v &= v - 1 {
					enabled++
				}
			}
		}
		s.Add("Interrupts", "GIC distributor", explorer.OrNone(groups), fmt.Sprintf("%d interrupt lines, %d enabled, affinity routing %s",
			32*(explorer.Bits(typer, 0, 5)+1), enabled, explorer.OnOff(explorer.Bits(ctlr, 4, 1) == 1 || explorer.Bits(ctlr, 5, 1) == 1)), "GICD.GICD_CTLR")
	}

	if waker, ok := s.R("GICR0", "GICR_WAKER"); ok {
		st := "awake"
		if explorer.Bits(waker, 1, 1) == 1 {
			st = "asleep"
		}
		s.Add("Interrupts", "GIC redistributor (CPU0)", st, "", "GICR0.GICR_WAKER")
	}

	on, total := 0, 0
	for i := 0; i < 96; i++ {
		if v, ok := s.R("CCM_CCGR", fmt.Sprintf("CCGR%d", i)); ok {
			total++
			if v&3 != 0 {
				on++
			}
		}
	}
	s.Add("Clocks & Power", "Clock root gates", fmt.Sprintf("%d / %d enabled", on, total), "CCM_CCGR0..95 domain 0", "CCM_CCGR.CCGR0")

	for n := 1; n <= 4; n++ {
		name := fmt.Sprintf("UART%d", n)
		ucr1, ok1 := s.R(name, "UCR1")
		ucr2, ok2 := s.R(name, "UCR2")
		if !ok1 || !ok2 || explorer.Bits(ucr1, 0, 1) == 0 {
			continue
		}
		cfg := fmt.Sprintf("%d%s%d", 7+explorer.Bits(ucr2, 5, 1), map[bool]string{false: "N", true: map[uint32]string{0: "E", 1: "O"}[explorer.Bits(ucr2, 7, 1)]}[explorer.Bits(ucr2, 8, 1) == 1], 1+explorer.Bits(ucr2, 6, 1))
		s.Add("I/O", name, []string{"TX off", "TX on"}[explorer.Bits(ucr2, 2, 1)]+" / "+[]string{"RX off", "RX on"}[explorer.Bits(ucr2, 1, 1)], cfg, name+".UCR1")
	}

	for n := 1; n <= 3; n++ {
		name := fmt.Sprintf("USDHC%d", n)
		ps, ok := s.R(name, "PRES_STATE")
		if !ok {
			continue
		}
		card := "no card"
		if explorer.Bits(ps, 16, 1) == 1 {
			card = "card inserted"
		}
		s.Add("I/O", name, card, "", name+".PRES_STATE")
	}

	for n := 1; n <= 3; n++ {
		name := fmt.Sprintf("WDOG%d", n)
		if wcr, ok := s.R(name, "WCR"); ok {
			st := "disabled"
			if explorer.Bits(wcr, 2, 1) == 1 {
				st = fmt.Sprintf("enabled, %.1f s timeout", 0.5*float64(explorer.Bits(wcr, 8, 8)+1))
			}
			s.Add("I/O", name, st, "", name+".WCR")
		}
	}

	if hpsr, ok := s.R("SNVS", "HPSR"); ok {
		states := map[uint32]string{0: "Init", 1: "Hard Fail", 3: "Soft Fail", 8: "Init Intermediate",
			9: "Check", 11: "Non-Secure", 13: "Trusted", 15: "Secure"}
		s.Add("Security", "SNVS SSM state", states[explorer.Bits(hpsr, 8, 4)], "", "SNVS.HPSR")
	}

	imx8mpFuses(s)
}

var tempGrades = []string{"Commercial (0..95 °C)", "Extended commercial (-20..105 °C)",
	"Industrial (-40..105 °C)", "Automotive (-40..125 °C)"}

func imx8mpFuses(s *explorer.Summarizer) {
	lo, ok1 := s.R("OCOTP", "UID_LOW")
	hi, ok2 := s.R("OCOTP", "UID_HIGH")
	xlo, ok3 := s.R("OCOTP", "UID_EXT_LOW")
	xhi, ok4 := s.R("OCOTP", "UID_EXT_HIGH")

	if ok1 && ok2 && ok3 && ok4 {
		s.Add("System", "Unique ID", fmt.Sprintf("%08X%08X%08X%08X", xhi, xlo, hi, lo), "OCOTP 128-bit UID", "OCOTP.UID_LOW")
	}

	if t3, ok := s.R("OCOTP", "TESTER3"); ok {
		// U-Boot mach-imx/cpu.c, Linux imx-cpufreq-dt.c
		s.Add("System", "Speed grade", fmt.Sprintf("%d MHz", 2300-100*explorer.Bits(t3, 8, 4)), "OCOTP TESTER3[11:8]", "OCOTP.TESTER3")
		s.Add("System", "Temperature grade", tempGrades[explorer.Bits(t3, 5, 2)], "OCOTP TESTER3[6:5]", "OCOTP.TESTER3")
	}

	if b, ok := s.R("OCOTP", "BOOT_CFG0"); ok {
		hab := "Open"
		if explorer.Bits(b, 25, 1) == 1 {
			hab = "Closed"
		}
		s.Add("Security", "HAB (SEC_CONFIG[1])", hab, "", "OCOTP.BOOT_CFG0")
	}

	if v, ok := s.R("OCOTP", "SRK0"); ok {
		srk := "not programmed"
		if v != 0 {
			srk = "programmed"
		}
		if l, ok := s.R("OCOTP", "LOCK"); ok && explorer.Bits(l, 9, 1) == 1 {
			srk += " (locked)"
		}
		s.Add("Security", "HAB SRK hash", srk, "OCOTP SRK0..7", "OCOTP.SRK0")
	}
}

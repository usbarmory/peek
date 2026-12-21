// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package ls3a5000 provides the register explorer database for
// Loongson 3A5000 / LS7A SoC registers.
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package ls3a5000

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

var _ = explorer.RegisterSoC(&explorer.SoC{
	Name:    "ls3a5000",
	Title:   "Loongson 3A5000 / LS7A",
	Arch:    "loong64",
	Tags:    []string{"virt_loong64", "ls3a5000"},
	DB:      []fs.FS{explorer.Sub(regsFS, "regs")},
	Summary: ls3a5000Summary,
})

func ls3a5000Summary(s *explorer.Summarizer) {
	if lcr, ok := s.R("UART0", "LCR"); ok && lcr != 0xff {
		parity := "N"
		if explorer.Bits(lcr, 3, 1) == 1 {
			parity = map[uint32]string{0: "O", 1: "E"}[explorer.Bits(lcr, 4, 1)]
		}
		s.Add("I/O", "UART0", fmt.Sprintf("%d%s%d", 5+explorer.Bits(lcr, 0, 2), parity, 1+explorer.Bits(lcr, 2, 1)), "16550 line control", "UART0.LCR")
	}

	if ctrl, ok := s.R("RTC", "RTC_CTRL"); ok && explorer.Bits(ctrl, 11, 1) == 0 {
		s.Add("Timers", "LS7A RTC (TOY)", "disabled", "RTC_CTRL.TOYEN clear", "RTC.RTC_CTRL")
	} else if t0, ok := s.R("RTC", "TOY_READ0"); ok {
		year, _ := s.R("RTC", "TOY_READ1")
		s.Add("Timers", "LS7A RTC (TOY)", fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", 1900+year, explorer.Bits(t0, 26, 6), explorer.Bits(t0, 21, 5),
			explorer.Bits(t0, 16, 5), explorer.Bits(t0, 10, 6), explorer.Bits(t0, 4, 6)), "time of year counter (year offset 1900)", "RTC.TOY_READ0")
	}

	lo, ok1 := s.R("PCH_PIC", "INT_MASK_LO")
	hi, ok2 := s.R("PCH_PIC", "INT_MASK_HI")

	if ok1 && ok2 {
		unmasked := 0
		for _, v := range []uint32{^lo, ^hi} {
			for ; v != 0; v &= v - 1 {
				unmasked++
			}
		}
		s.Add("Interrupts", "LS7A PCH PIC", fmt.Sprintf("%d of 64 inputs unmasked", unmasked), "", "PCH_PIC.INT_MASK_LO")
	}
}

// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package fu540 provides the register explorer database for
// SiFive FU540 SoC registers.
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package fu540

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

// FU540 reference clock (hfclk)
const fu540RefHz = 33.333333e6

var _ = explorer.RegisterSoC(&explorer.SoC{
	Name:  "fu540",
	Title: "SiFive FU540",
	Arch:  "riscv64",
	Tags:  []string{"sifive_u", "fu540"},
	DB:    []fs.FS{explorer.Sub(regsFS, "regs")},
	Detect: func(e *explorer.Explorer) {
		e.Revision = e.Model + ", " + e.Revision
		e.Model = "SiFive FU540"
	},
	Summary: fu540Summary,
})

func fu540PLL(cfg uint32) float64 {
	if explorer.Bits(cfg, 24, 1) == 1 {
		return fu540RefHz
	}

	divr := float64(explorer.Bits(cfg, 0, 6) + 1)
	divf := float64(2 * (explorer.Bits(cfg, 6, 9) + 1))
	divq := float64(uint64(1) << explorer.Bits(cfg, 15, 3))

	return fu540RefHz / divr * divf / divq
}

func fu540Summary(s *explorer.Summarizer) {
	core := 0.0

	if cfg, ok := s.R("PRCI", "COREPLLCFG0"); ok {
		core = fu540PLL(cfg)
		lock := "not locked"
		if explorer.Bits(cfg, 31, 1) == 1 {
			lock = "locked"
		}
		if sel, ok := s.R("PRCI", "CORECLKSEL"); ok && sel&1 == 1 {
			core = fu540RefHz
			lock += ", core runs from hfclk"
		}
		s.Add("Clocks", "Core clock", explorer.MHz(core), "core PLL "+lock, "PRCI.COREPLLCFG0")
		s.Add("Clocks", "Peripheral clock (tlclk)", explorer.MHz(core/2), "core clock / 2", "PRCI.CORECLKSEL")
	}

	if cfg, ok := s.R("PRCI", "DDRPLLCFG0"); ok {
		s.Add("Clocks", "DDR PLL", explorer.MHz(fu540PLL(cfg)), "", "PRCI.DDRPLLCFG0")
	}

	for _, u := range []string{"UART0", "UART1"} {
		tx, ok1 := s.R(u, "TXCTRL")
		div, ok2 := s.R(u, "DIV")
		if !ok1 || !ok2 {
			continue
		}
		st := []string{"TX off", "TX on"}[tx&1]
		if rx, ok := s.R(u, "RXCTRL"); ok {
			st += " / " + []string{"RX off", "RX on"}[rx&1]
		}
		detail := fmt.Sprintf("%d stop bit(s)", 1+explorer.Bits(tx, 1, 1))
		if core > 0 && div > 0 {
			detail = fmt.Sprintf("%.0f baud, %s", core/2/float64(div+1), detail)
		} else if div == 0 {
			detail = "divisor not programmed, " + detail
		}
		s.Add("I/O", u, st, detail, u+".TXCTRL")
	}

	if mtime, ok := s.R64("CLINT", "MTIME"); ok {
		s.Add("Timers", "CLINT mtime", fmt.Sprintf("%d", mtime), "RTCCLK ticks since reset", "CLINT.MTIME")
	}

	enabled := 0
	for i := 0; i < 2; i++ {
		if v, ok := s.R("PLIC", fmt.Sprintf("ENABLE_C0_%d", i)); ok {
			for ; v != 0; v &= v - 1 {
				enabled++
			}
		}
	}

	if th, ok := s.R("PLIC", "THRESHOLD_C0"); ok {
		pending := 0
		for i := 0; i < 2; i++ {
			if v, ok := s.R("PLIC", fmt.Sprintf("PENDING%d", i)); ok {
				for ; v != 0; v &= v - 1 {
					pending++
				}
			}
		}
		s.Add("Interrupts", "PLIC (hart 0 M-mode)", fmt.Sprintf("%d sources enabled", enabled), fmt.Sprintf("threshold %d, %d pending", th, pending), "PLIC.ENABLE_C0_0")
	}
}

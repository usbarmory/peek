// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package arm provides the register explorer database for
// ARMv7-A CPU registers (CP15 system control coprocessor).
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package arm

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
	Name:  "arm",
	Title: "ARMv7-A",
	Arch:  "arm",
	DB:    explorer.Sub(regsFS, "regs"),
	Bus:   hwBus,
	Detect: func(e *explorer.Explorer) {
		if midr, ok := e.Bus().ReadCPU("MIDR"); ok {
			e.Model = fmt.Sprintf("ARM part %#x", explorer.Bits64(midr, 4, 12))
			if explorer.Bits64(midr, 4, 12) == 0xc07 {
				e.Model = "Cortex-A7"
			}
		}
	},
	Summary: armSummary,
})

func armSummary(s *explorer.Summarizer) {
	if midr, ok := s.R("CPU", "MIDR"); ok {
		part := "unknown"
		if explorer.Bits(midr, 4, 12) == 0xc07 {
			part = "Cortex-A7"
		}
		s.Add("CPU", "Core", fmt.Sprintf("ARM %s r%dp%d", part, explorer.Bits(midr, 20, 4), explorer.Bits(midr, 0, 4)),
			fmt.Sprintf("MIDR %#08x", midr), "CPU.MIDR")
	}

	if cpsr, ok := s.R("CPU", "CPSR"); ok {
		modes := map[uint32]string{0x10: "User", 0x11: "FIQ", 0x12: "IRQ", 0x13: "Supervisor",
			0x16: "Monitor", 0x17: "Abort", 0x1a: "Hyp", 0x1b: "Undefined", 0x1f: "System"}
		var masks []string
		for _, m := range []struct {
			bit  int
			name string
		}{{8, "A"}, {7, "I"}, {6, "F"}} {
			if explorer.Bits(cpsr, m.bit, 1) == 1 {
				masks = append(masks, m.name)
			}
		}
		mask := "none"
		if len(masks) > 0 {
			mask = strings.Join(masks, "")
		}
		s.Add("CPU", "Mode", modes[explorer.Bits(cpsr, 0, 5)], "masked exceptions: "+mask, "CPU.CPSR")
	}

	if sctlr, ok := s.R("CPU", "SCTLR"); ok {
		onoff := func(b int) string {
			if explorer.Bits(sctlr, b, 1) == 1 {
				return "on"
			}
			return "off"
		}
		s.Add("CPU", "MMU / caches", fmt.Sprintf("MMU %s, D$ %s, I$ %s", onoff(0), onoff(2), onoff(12)),
			"branch prediction "+onoff(11), "CPU.SCTLR")
	}

	if frq, ok := s.R("CPU", "CNTFRQ"); ok && frq != 0 {
		lo, ok1 := s.R("CPU", "CNTPCT_LO")
		hi, ok2 := s.R("CPU", "CNTPCT_HI")
		if ok1 && ok2 {
			cnt := uint64(hi)<<32 | uint64(lo)
			up := time.Duration(float64(cnt) / float64(frq) * 1e9).Truncate(time.Second)
			s.Add("CPU", "Generic timer", up.String(), fmt.Sprintf("CNTPCT at %s", explorer.MHz(float64(frq))), "CPU.CNTPCT_LO")
		}
	}
}

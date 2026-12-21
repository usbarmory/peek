// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package loong64 provides the register explorer database for
// LoongArch64 CPU registers (CSRs, CPUCFG words, IOCSR space).
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package loong64

import (
	"embed"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

var _ = explorer.Register(&explorer.Platform{
	Name:    "loong64",
	Title:   "LoongArch64",
	Arch:    "loong64",
	DB:      explorer.Sub(regsFS, "regs"),
	Bus:     hwBus,
	Detect:  loongDetect,
	Need:    loongNeed,
	CPU:     loongCPU,
	Summary: loongSummary,
})

type loongState struct {
	cfg1, cfg2 uint64
}

func loongDetect(e *explorer.Explorer) {
	x := &loongState{}
	e.State = x

	// CPUCFG is available at every privilege level
	prid, _ := e.Bus().ReadCPU("CPUCFG0")
	x.cfg1, _ = e.Bus().ReadCPU("CPUCFG1")
	x.cfg2, _ = e.Bus().ReadCPU("CPUCFG2")

	e.Model = map[uint64]string{0x11: "Loongson LA464", 0x14: "Loongson LA664"}[explorer.Bits64(prid, 8, 8)]

	if e.Model == "" {
		e.Model = fmt.Sprintf("LoongArch PRID %#x", prid)
	}

	if loongNeed(e, "iocsr") {
		name := e.Bus().ReadIO(0x20, 64)
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, name)
		if n := strings.TrimRight(string(b), "\x00"); n != "" {
			e.Model = "Loongson-" + n
		}
	}

	e.Family = []string{"LA32R", "LA32", "LA64", "?"}[explorer.Bits64(x.cfg1, 0, 2)]
	e.Revision = fmt.Sprintf("PRID %#x", prid)
}

func loongNeed(e *explorer.Explorer, token string) bool {
	x := e.State.(*loongState)

	switch token {
	case "iocsr":
		return explorer.Bits64(x.cfg1, 3, 1) == 1
	}

	return false
}

func loongCPU(e *explorer.Explorer) string {
	id, ok := e.Bus().ReadCPU("CPUID")

	if !ok {
		return ""
	}

	return fmt.Sprintf("core %d", explorer.Bits64(id, 0, 9))
}

func loongSummary(s *explorer.Summarizer) {
	x := s.E.State.(*loongState)

	s.Add("CPU", "Core", s.E.Model, s.E.Revision, "CPUCFG.CPUCFG0")
	s.Add("CPU", "Executing on", loongCPU(s.E), "CSR.CPUID", "CPU.CPUID")

	var feat []string
	for _, f := range []struct {
		v    uint64
		b    int
		name string
	}{{x.cfg2, 0, "FP"}, {x.cfg2, 6, "LSX"}, {x.cfg2, 7, "LASX"}, {x.cfg2, 9, "Crypto"}, {x.cfg2, 10, "LVZ"},
		{x.cfg2, 22, "LAM"}, {x.cfg1, 25, "CRC"}, {x.cfg1, 20, "UAL"}, {x.cfg2, 14, "constant timer"}} {
		if explorer.Bits64(f.v, f.b, 1) == 1 {
			feat = append(feat, f.name)
		}
	}
	s.Add("CPU", "ISA features", s.E.Family, explorer.OrNone(feat), "CPUCFG.CPUCFG2")
	s.Add("CPU", "Address sizes", fmt.Sprintf("%d-bit physical, %d-bit virtual", explorer.Bits64(x.cfg1, 4, 8)+1, explorer.Bits64(x.cfg1, 12, 8)+1), "", "CPUCFG.CPUCFG1")

	if crmd, ok := s.R64("CPU", "CRMD"); ok {
		mode := "direct address (DA)"
		if explorer.Bits64(crmd, 4, 1) == 1 {
			mode = "paging (PG)"
		}
		s.Add("CPU", "Mode", fmt.Sprintf("PLV%d, %s", explorer.Bits64(crmd, 0, 2), mode),
			"interrupts "+map[bool]string{true: "enabled", false: "disabled"}[explorer.Bits64(crmd, 2, 1) == 1], "CPU.CRMD")
	}

	var dmw []string
	for i := 0; i < 4; i++ {
		if v, ok := s.R64("CPU", fmt.Sprintf("DMW%d", i)); ok && v&0x9 != 0 {
			dmw = append(dmw, fmt.Sprintf("%#xxxx… %s", explorer.Bits64(v, 60, 4), []string{"SUC", "CC", "WUC", "?"}[explorer.Bits64(v, 4, 2)]))
		}
	}
	s.Add("Memory", "Direct mapping windows", explorer.OrNone(dmw), "DMW0-3 (virtual segment, memory type)", "CPU.DMW0")

	cc, ok1 := s.R("CPUCFG", "CPUCFG4")
	md, ok2 := s.R("CPUCFG", "CPUCFG5")
	cnt, ok3 := s.R64("CPU", "STABLE_COUNTER")

	if ok1 && ok2 && ok3 && cc != 0 {
		mul, div := float64(explorer.Bits(md, 0, 16)), float64(explorer.Bits(md, 16, 16))
		if mul == 0 {
			mul = 1
		}
		if div == 0 {
			div = 1
		}
		hz := float64(cc) * mul / div
		up := time.Duration(float64(cnt) / hz * 1e9).Truncate(time.Second)
		detail := up.String() + " count since reset"
		if tcfg, ok := s.R64("CPU", "TCFG"); ok {
			detail += ", timer " + map[bool]string{true: "enabled", false: "disabled"}[tcfg&1 == 1]
		}
		s.Add("Timers", "Stable counter", explorer.MHz(hz), detail, "CPU.STABLE_COUNTER")
	}

	if estat, ok := s.R64("CPU", "ESTAT"); ok {
		ecfg, _ := s.R64("CPU", "ECFG")
		s.Add("Interrupts", "Local interrupts", fmt.Sprintf("enabled %#x", explorer.Bits64(ecfg, 0, 13)), fmt.Sprintf("pending %#x", explorer.Bits64(estat, 0, 13)), "CPU.ECFG")
	}

	if f, ok := s.R("IOCSR", "FEATURES"); ok {
		vendor, _ := s.R64("IOCSR", "VENDOR")
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, vendor)
		feat := explorer.FlagList(uint64(f), map[int]string{0: "temp sensor", 2: "MSI", 3: "EXTIOI", 4: "IPI", 5: "freq control", 11: "VM"}, []int{0, 2, 3, 4, 5, 11})
		s.Add("System", "IOCSR", strings.TrimRight(string(b), "\x00"), explorer.OrNone(feat), "IOCSR.FEATURES")
	}
}

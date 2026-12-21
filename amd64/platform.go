// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package amd64 provides the register explorer database for
// AMD64 (x86-64) CPU registers: control, segment and descriptor table
// registers, CPUID leaves, MSRs and platform devices (local APIC, x2APIC,
// I/O APIC, 8259 PIC, HPET, 16550 UARTs, legacy ports).
//
// It registers itself with package explorer when imported, the parent
// peek package imports it according to GOARCH and build tags.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago.
package amd64

import (
	"embed"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/internal/database"
)

//go:embed regs/*.regs
var regsFS embed.FS

const (
	msrMTRRCAP   = 0xfe
	msrSEVStatus = 0xc0010131
)

// x86 holds the capabilities detected at initialization, CPUID leaves are
// immutable so they are cached.
type x86 struct {
	vendor string
	brand  string
	hyp    string

	maxLeaf, maxExt, maxHyp uint32

	sig                     uint32
	f1ecx, f1edx            uint32
	f6ecx                   uint32
	f7ebx, f7ecx, f7edx     uint32
	e1ecx, e1edx            uint32
	e7edx, e8ebx, e1Feax    uint32
	kvmFeatures             uint32
	osxsave                 bool
	sev, sevES, sevSNP      bool
	mtrrVar                 int
	mtrrFix                 bool
	family, model, stepping uint32
}

func bit(v uint32, n int) bool {
	return (v>>n)&1 == 1
}

var _ = explorer.Register(&explorer.Platform{
	Name:    "amd64",
	Title:   "AMD64",
	Arch:    "amd64",
	DB:      explorer.Sub(regsFS, "regs"),
	Bus:     hwBus,
	Detect:  x86Detect,
	Need:    x86Need,
	Allow:   x86Allow,
	CPU:     x86CPU,
	Summary: x86Summary,
})

func regsASCII(regs ...uint32) string {
	b := make([]byte, 4*len(regs))

	for i, r := range regs {
		binary.LittleEndian.PutUint32(b[4*i:], r)
	}

	return strings.TrimSpace(strings.TrimRight(string(b), "\x00"))
}

func x86Detect(e *explorer.Explorer) {
	x := &x86{}
	e.State = x
	b := e.Bus()

	var ebx, ecx, edx uint32

	x.maxLeaf, ebx, ecx, edx = b.CPUID(0, 0)
	x.vendor = regsASCII(ebx, edx, ecx)

	if x.maxLeaf >= 1 {
		x.sig, _, x.f1ecx, x.f1edx = b.CPUID(1, 0)
	}

	if x.maxLeaf >= 6 {
		_, _, x.f6ecx, _ = b.CPUID(6, 0)
	}

	if x.maxLeaf >= 7 {
		_, x.f7ebx, x.f7ecx, x.f7edx = b.CPUID(7, 0)
	}

	x.maxExt, _, _, _ = b.CPUID(0x80000000, 0)

	if x.maxExt < 0x80000000 || x.maxExt > 0x8000ffff {
		x.maxExt = 0
	}

	if x.maxExt >= 0x80000001 {
		_, _, x.e1ecx, x.e1edx = b.CPUID(0x80000001, 0)
	}

	if x.maxExt >= 0x80000004 {
		var r []uint32
		for l := uint32(0x80000002); l <= 0x80000004; l++ {
			a, b2, c, d := b.CPUID(l, 0)
			r = append(r, a, b2, c, d)
		}
		x.brand = regsASCII(r...)
	}

	if x.maxExt >= 0x80000007 {
		_, _, _, x.e7edx = b.CPUID(0x80000007, 0)
	}

	if x.maxExt >= 0x80000008 {
		_, x.e8ebx, _, _ = b.CPUID(0x80000008, 0)
	}

	if x.maxExt >= 0x8000001f {
		x.e1Feax, _, _, _ = b.CPUID(0x8000001f, 0)
	}

	if bit(x.f1ecx, 31) {
		var maxHyp uint32
		maxHyp, ebx, ecx, edx = b.CPUID(0x40000000, 0)
		x.hyp = regsASCII(ebx, ecx, edx)

		if maxHyp >= 0x40000000 && maxHyp <= 0x400000ff {
			x.maxHyp = maxHyp
		}

		if x.hyp == "KVMKVMKVM" && x.maxHyp >= 0x40000001 {
			x.kvmFeatures, _, _, _ = b.CPUID(0x40000001, 0)
		}
	}

	x.stepping = x.sig & 0xf
	x.model = (x.sig >> 4) & 0xf
	x.family = (x.sig >> 8) & 0xf

	if x.family == 0xf {
		x.family += (x.sig >> 20) & 0xff
	}

	if x.family == 0x6 || x.family >= 0xf {
		x.model |= ((x.sig >> 16) & 0xf) << 4
	}

	if cr4, ok := b.ReadCPU("CR4"); ok {
		x.osxsave = (cr4>>18)&1 == 1
	}

	// AMD SEV status, read as TamaGo itself does (kvm/sev). SEV-ES/SNP
	// guests trap MSR, port and MMIO accesses (#VC) and are restricted.
	if x86Need(e, "amd_sev") {
		st := b.ReadMSR(msrSEVStatus)
		x.sev, x.sevES, x.sevSNP = st&1 == 1, st&2 == 2, st&4 == 4
	}

	if x86Need(e, "mtrr") {
		cap := b.ReadMSR(msrMTRRCAP)
		x.mtrrVar = int(cap & 0xff)
		x.mtrrFix = (cap>>8)&1 == 1
	}

	e.Family = x.vendor
	e.Model = x.brand

	if e.Model == "" {
		e.Model = x.vendor
	}

	e.Revision = fmt.Sprintf("family %#x model %#x stepping %d", x.family, x.model, x.stepping)

	switch {
	case !bit(x.f1ecx, 31):
		e.Info = append(e.Info, "bare metal")
	case x.hyp == "TCGTCGTCGTCG":
		e.Native = false
		e.Info = append(e.Info, "QEMU TCG emulation")
	case x.hyp == "KVMKVMKVM":
		e.Info = append(e.Info, "KVM guest")
	case x.hyp != "":
		e.Info = append(e.Info, "hypervisor: "+x.hyp)
	}

	switch {
	case x.sevSNP:
		e.Info = append(e.Info, "SEV-SNP guest")
	case x.sevES:
		e.Info = append(e.Info, "SEV-ES guest")
	case x.sev:
		e.Info = append(e.Info, "SEV guest")
	}
}

func x86State(e *explorer.Explorer) *x86 {
	return e.State.(*x86)
}

func x86Need(e *explorer.Explorer, token string) bool {
	x := x86State(e)
	msr := bit(x.f1edx, 5)
	amd := x.vendor == "AuthenticAMD"
	kvm := x.hyp == "KVMKVMKVM" && x.maxHyp >= 0x40000001

	if v, ok := strings.CutPrefix(token, "leaf:"); ok {
		n, err := strconv.ParseUint(v, 0, 32)
		if err != nil {
			return false
		}
		if n >= 0x80000000 {
			return x.maxExt >= uint32(n)
		}
		return x.maxLeaf >= uint32(n)
	}

	if v, ok := strings.CutPrefix(token, "hypleaf:"); ok {
		n, err := strconv.ParseUint(v, 0, 32)
		return err == nil && x.maxHyp >= uint32(n)
	}

	if v, ok := strings.CutPrefix(token, "mtrr_var"); ok {
		n, err := strconv.Atoi(v)
		return err == nil && msr && bit(x.f1edx, 12) && n < x.mtrrVar
	}

	switch token {
	case "intel":
		return x.vendor == "GenuineIntel"
	case "amd":
		return amd
	case "hypervisor":
		return bit(x.f1ecx, 31)
	case "kvm":
		return kvm
	case "osxsave":
		return x.osxsave
	case "msr":
		return msr
	case "tsc":
		return msr && bit(x.f1edx, 4)
	case "tsc_insn":
		return bit(x.f1edx, 4)
	case "apic":
		return msr && bit(x.f1edx, 9)
	case "x2apic":
		return msr && bit(x.f1ecx, 21)
	case "pat":
		return msr && bit(x.f1edx, 16)
	case "mtrr":
		return msr && bit(x.f1edx, 12)
	case "mtrr_fix":
		return msr && bit(x.f1edx, 12) && x.mtrrFix
	case "sep":
		return msr && bit(x.f1edx, 11)
	case "mca":
		return msr && bit(x.f1edx, 14) && bit(x.f1edx, 7)
	case "vmx":
		return msr && bit(x.f1ecx, 5)
	case "smx":
		return msr && bit(x.f1ecx, 6)
	case "lm":
		return msr && bit(x.e1edx, 29)
	case "syscall":
		return msr && bit(x.e1edx, 29) && bit(x.e1edx, 11)
	case "rdtscp":
		return msr && bit(x.e1edx, 27)
	case "rdpid":
		return msr && bit(x.f7ecx, 22)
	case "tsc_adjust":
		return msr && bit(x.f7ebx, 1)
	case "spec_ctrl":
		return msr && (bit(x.f7edx, 26) || bit(x.f7edx, 27) || bit(x.f7edx, 31) ||
			amd && (bit(x.e8ebx, 14) || bit(x.e8ebx, 15) || bit(x.e8ebx, 24)))
	case "arch_capabilities":
		return msr && bit(x.f7edx, 29)
	case "aperfmperf":
		return msr && bit(x.f6ecx, 0)
	case "hwpstate":
		return msr && bit(x.e7edx, 7)
	case "amd_sev":
		return msr && amd && x.maxExt >= 0x8000001f && bit(x.e1Feax, 1)
	case "kvm_clocksource":
		return msr && kvm && bit(x.kvmFeatures, 0)
	case "kvm_clocksource2":
		return msr && kvm && bit(x.kvmFeatures, 3)
	case "kvm_async_pf":
		return msr && kvm && bit(x.kvmFeatures, 4)
	case "kvm_steal_time":
		return msr && kvm && bit(x.kvmFeatures, 5)
	case "kvm_pv_eoi":
		return msr && kvm && bit(x.kvmFeatures, 6)
	}

	return false
}

func x86Allow(e *explorer.Explorer, p *database.Peripheral) (bool, string) {
	x := x86State(e)

	if !(x.sevES || x.sevSNP) {
		return true, ""
	}

	for _, r := range p.Registers {
		switch r.Space {
		case database.SpaceMSR, database.SpaceIO, database.SpaceMMIO:
			return false, "SEV-ES/SNP guest: MSR, port and MMIO accesses trap to the #VC handler"
		}
	}

	return true, ""
}

func x86CPU(e *explorer.Explorer) string {
	x := x86State(e)

	if x.maxLeaf >= 0xb && bit(x.f1ecx, 21) {
		_, _, _, id := e.Bus().CPUID(0xb, 0)
		return fmt.Sprintf("APIC ID %d", id)
	}

	_, ebx, _, _ := e.Bus().CPUID(1, 0)

	return fmt.Sprintf("APIC ID %d", ebx>>24)
}

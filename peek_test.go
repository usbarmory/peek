// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !tamago

package peek_test

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	_ "github.com/usbarmory/peek"
	"github.com/usbarmory/peek/arm64"
	. "github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/internal/database"
	"github.com/usbarmory/peek/loong64"
	"github.com/usbarmory/peek/riscv64"
	"github.com/usbarmory/peek/sim"
	"github.com/usbarmory/peek/web"
)

// sysRegNames lists the named CPU registers implemented by each bare metal
// bus.
var sysRegNames = map[string][]string{
	"arm64":   arm64.SysRegNames,
	"riscv64": riscv64.SysRegNames,
	"loong64": loong64.SysRegNames,
}

// ocotpGate is the i.MX6UL CCM_CCGR2 register (OCOTP clock gate).
const ocotpGate = database.CCMCCGR0 + 2*4

type socNamer interface {
	SoC() string
}

func byName(e *Explorer, name string) *database.Peripheral {
	for _, p := range e.Peripherals() {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// recBus records every access and fails on reads that the safety rules
// forbid: skipped registers, locations not in the database, width
// mismatches.
type recBus struct {
	Bus
	t       *testing.T
	allowed map[string]map[int]bool // location -> widths
	forbid  map[string]string
	reads   map[string]int
	over    map[string]uint64 // overridden values
}

func loc(space string, addr uint64) string {
	return fmt.Sprintf("%s:%#x", space, addr)
}

func newRecBus(t *testing.T, inner Bus, periphs []*database.Peripheral) *recBus {
	b := &recBus{Bus: inner, t: t, allowed: map[string]map[int]bool{}, forbid: map[string]string{},
		reads: map[string]int{}, over: map[string]uint64{}}

	for _, p := range periphs {
		for _, c := range p.Conds {
			if c.Space != database.SpaceCP {
				b.allow(loc(c.Space, c.Addr), 32)
			}
		}
		for _, r := range p.Registers {
			switch r.Space {
			case database.SpaceCP, database.SpaceCPUID:
				continue
			}
			l := loc(r.Space, r.Addr)
			if r.Skip != "" {
				b.forbid[l] = p.Name + "." + r.Name
			} else {
				b.allow(l, r.Width)
			}
		}
	}

	return b
}

func (b *recBus) allow(l string, width int) {
	if b.allowed[l] == nil {
		b.allowed[l] = map[int]bool{}
	}
	b.allowed[l][width] = true
}

func (b *recBus) check(space string, addr uint64, width int) string {
	l := loc(space, addr)
	if name, bad := b.forbid[l]; bad {
		b.t.Fatalf("read of side-effect register %s", name)
	}
	if w, ok := b.allowed[l]; !ok || (space != database.SpaceMSR && !w[width]) {
		b.t.Fatalf("%d-bit read of non-database location %s", width, l)
	}
	b.reads[l]++
	return l
}

func (b *recBus) ReadMMIO(addr uint64, width int) uint64 {
	l := b.check(database.SpaceMMIO, addr, width)
	if v, ok := b.over[l]; ok {
		return v
	}
	return b.Bus.ReadMMIO(addr, width)
}

func (b *recBus) ReadIO(port uint16, width int) uint64 {
	b.check(database.SpaceIO, uint64(port), width)
	return b.Bus.ReadIO(port, width)
}

func (b *recBus) ReadMSR(index uint32) uint64 {
	l := b.check(database.SpaceMSR, uint64(index), 64)
	if v, ok := b.over[l]; ok {
		return v
	}
	return b.Bus.ReadMSR(index)
}

func mustSim(t *testing.T, platform, variant string) Bus {
	b, err := sim.New(platform, variant)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readAll(t *testing.T, e *Explorer) map[string]*Snapshot {
	t.Helper()

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("hardware exception during read: %v", r)
		}
	}()

	out := map[string]*Snapshot{}
	for _, p := range e.Peripherals() {
		s, err := e.Read(p.Name)
		if err != nil {
			t.Fatal(err)
		}
		out[p.Name] = s
	}
	e.Access()
	e.Summary()
	return out
}

// dbFor returns the whole database, including the peripheral variants of
// every family (each explorer only keeps those matching its family).
func dbFor(t *testing.T, platform, soc string) (periphs []*database.Peripheral) {
	seen := map[string]bool{}

	for _, v := range sim.Variants(platform) {
		e, err := NewWith(platform, soc, mustSim(t, platform, v))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range e.Peripherals() {
			if k := fmt.Sprintf("%s %#x %v", p.Name, p.Base, p.Fam); !seen[k] {
				seen[k] = true
				periphs = append(periphs, p)
			}
		}
	}

	return
}

func TestDatabases(t *testing.T) {
	for _, name := range Platforms() {
		for _, soc := range append([]string{"none"}, SoCs(name)...) {
			periphs := dbFor(t, name, soc)

			regs, fields, skipped := 0, 0, 0
			for _, p := range periphs {
				for _, r := range p.Registers {
					regs++
					fields += len(r.Fields)
					if r.Skip != "" {
						skipped++
					}
				}
			}

			t.Logf("%-8s %-9s %3d blocks, %4d registers (%2d never read), %4d fields", name, soc, len(periphs), regs, skipped, fields)
		}
	}
}

// TestSysRegCoverage verifies that every named CPU register of the
// databases is implemented by the corresponding bare metal bus.
func TestSysRegCoverage(t *testing.T) {
	for arch, names := range sysRegNames {
		have := map[string]bool{}
		for _, n := range names {
			have[n] = true
		}
		for _, soc := range append([]string{"none"}, SoCs(arch)...) {
			for _, p := range dbFor(t, arch, soc) {
				for _, r := range p.Registers {
					if r.Space == database.SpaceCP && r.Skip == "" && !have[r.Name] {
						t.Errorf("%s: %s.%s has no bus accessor", arch, p.Name, r.Name)
					}
				}
			}
		}
	}
}

// TestAllPlatforms reads every block of every simulated variant through a
// recording bus: strict simulators panic on accesses which would trap on
// hardware, the recording bus fails on skipped or undeclared locations.
func TestAllPlatforms(t *testing.T) {
	for _, plat := range Platforms() {
		for _, v := range sim.Variants(plat) {
			t.Run(plat+"/"+v, func(t *testing.T) {
				sb := mustSim(t, plat, v)
				e0, err := NewPlatform(plat, sb)
				if err != nil {
					t.Fatal(err)
				}
				b := newRecBus(t, sb, e0.Peripherals())
				e, err := NewPlatform(plat, socBus{b, sb})
				if err != nil {
					t.Fatal(err)
				}
				snaps := readAll(t, e)

				n, blocked, gated := 0, 0, 0
				for _, s := range snaps {
					n += len(s.Values)
					gated += len(s.Missing)
					if !s.Accessible {
						blocked++
					}
				}
				t.Logf("%s [%s]: %d registers read, %d gated by capability, %d blocks not accessible, %d summary items",
					e.Model, e.Title(), n, gated, blocked, len(e.Summary().Items))

				if n == 0 {
					t.Fatal("nothing read")
				}
			})
		}
	}
}

// socBus forwards the SoC name of a simulated bus through a wrapper.
type socBus struct {
	Bus
	inner Bus
}

func (b socBus) SoC() string {
	if n, ok := b.inner.(socNamer); ok {
		return n.SoC()
	}
	return ""
}

func TestIMX6ULSafety(t *testing.T) {
	periphs := dbFor(t, "arm", "imx6ul")

	for _, fam := range []string{"UL", "ULL", "ULZ"} {
		t.Run(fam, func(t *testing.T) {
			sb := mustSim(t, "arm", fam)
			b := newRecBus(t, sb, periphs)
			e, err := NewPlatform("arm", socBus{b, sb})
			if err != nil {
				t.Fatal(err)
			}
			snaps := readAll(t, e)

			for _, p := range e.Peripherals() {
				s := snaps[p.Name]
				want := len(p.Fam) == 0 || slices.Contains(p.Fam, fam)
				for _, c := range p.Conds {
					v := sb.ReadMMIO(c.Addr, 32) & c.Mask
					if c.NonZero && v == 0 || !c.NonZero && v != c.Value {
						want = false
					}
				}
				if s.Accessible != want {
					t.Errorf("%s on %s: accessible=%v want %v (%s)", p.Name, fam, s.Accessible, want, s.Reason)
				}
			}
		})
	}
}

func TestIMX6ULClockGate(t *testing.T) {
	periphs := dbFor(t, "arm", "imx6ul")
	sb := mustSim(t, "arm", "ULL")
	b := newRecBus(t, sb, periphs)
	b.over[loc("", database.CCMCCGR0+5*4)] = 0xffffffff &^ (3 << 24) // CCGR5 CG12 (UART1) off

	e, _ := NewPlatform("arm", socBus{b, sb})
	s, _ := e.Read("UART1")

	if s.Accessible || !strings.Contains(s.Reason, "CCGR5 CG12") {
		t.Fatalf("UART1 accessible with clock gated: %+v", s)
	}

	for _, r := range byName(e, "UART1").Registers {
		if b.reads[loc("", r.Addr)] > 0 {
			t.Fatalf("UART1.%s read with clock gated", r.Name)
		}
	}
}

func TestIMX6ULAmbiguous(t *testing.T) {
	periphs := dbFor(t, "arm", "imx6ul")
	sb := mustSim(t, "arm", "ULL")
	b := newRecBus(t, sb, periphs)
	b.over[loc("", ocotpGate)] = 0 // OCOTP clock off: cannot tell ULL from ULZ

	e, _ := NewPlatform("arm", socBus{b, sb})

	if !e.Ambiguous {
		t.Fatal("expected ambiguous model")
	}

	if s, _ := e.Read("ENET1"); s.Accessible {
		t.Fatal("ENET1 must not be read when ULZ cannot be excluded")
	}
}

func TestX86Safety(t *testing.T) {
	periphs := dbFor(t, "amd64", "")

	for _, v := range []string{"kvm-intel", "kvm-amd-sev", "tcg", "sev-snp"} {
		t.Run(v, func(t *testing.T) {
			b := newRecBus(t, mustSim(t, "amd64", v), periphs)
			e, err := NewPlatform("amd64", b)
			if err != nil {
				t.Fatal(err)
			}
			snaps := readAll(t, e)

			n := 0
			for _, s := range snaps {
				n += len(s.Values)
			}
			t.Logf("%s (%v): %d registers read", e.Model, e.Info, n)

			acc := func(p string) bool { return snaps[p].Accessible }

			switch v {
			case "kvm-intel":
				if !acc("LAPIC") || acc("X2APIC") || !acc("HPET") {
					t.Errorf("kvm-intel: LAPIC %v X2APIC %v HPET %v", acc("LAPIC"), acc("X2APIC"), acc("HPET"))
				}
				if _, ok := snaps["MSR"].Values["IA32_ARCH_CAPABILITIES"]; !ok {
					t.Error("ARCH_CAPABILITIES not read on Intel")
				}
			case "kvm-amd-sev":
				if acc("HPET") {
					t.Error("absent HPET must not be read")
				}
				if _, ok := snaps["MSR"].Values["AMD_SEV_STATUS"]; !ok {
					t.Error("SEV_STATUS not read on SEV guest")
				}
			case "tcg":
				if _, ok := snaps["CPU"].Values["XCR0"]; ok {
					t.Error("XGETBV executed with CR4.OSXSAVE clear")
				}
				if e.Native {
					t.Error("TCG must be reported as emulated")
				}
			case "sev-snp":
				for _, p := range []string{"MSR", "LAPIC", "HPET", "COM1", "LEGACY"} {
					if acc(p) {
						t.Errorf("%s accessible on SEV-SNP guest", p)
					}
				}
				if !acc("CPUID") || !acc("CPU") {
					t.Error("CPUID/CPU must remain accessible")
				}
			}
		})
	}
}

func TestX86Summary(t *testing.T) {
	e, err := NewPlatform("amd64", mustSim(t, "amd64", "kvm-intel"))
	if err != nil {
		t.Fatal(err)
	}

	sum := e.Summary()
	for _, it := range sum.Items {
		t.Logf("%-10s %-24s %-30s %s", it.Group, it.Label, it.Value, it.Detail)
	}

	find := func(label string) string {
		for _, it := range sum.Items {
			if it.Label == label {
				return it.Value
			}
		}
		return ""
	}

	for label, want := range map[string]string{
		"Processor":  "Intel(R) Xeon(R) Platinum 8480+",
		"Privilege":  "ring 0",
		"Paging":     "4-level (48-bit linear)",
		"TSC":        "2.000 GHz",
		"Local APIC": "xAPIC",
		"PAT":        "WB WT UC- UC WB WT UC- UC",
		"COM1":       "8N1",
	} {
		if got := find(label); !strings.HasPrefix(got, want) {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
}

func TestIMX6ULSummary(t *testing.T) {
	e, _ := NewPlatform("arm", mustSim(t, "arm", "ULL"))
	sum := e.Summary()

	find := func(label string) string {
		for _, it := range sum.Items {
			if it.Label == label {
				return it.Value
			}
		}
		return ""
	}

	for label, want := range map[string]string{
		"ARM core": "900.00 MHz", "AHB": "132.00 MHz", "IPG": "66.00 MHz",
		"UART root": "80.00 MHz", "DRAM (CS0)": "512 MB DDR3", "VDD_ARM (LDO_ARM)": "1.150 V",
	} {
		if got := find(label); got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
}

func TestHTTP(t *testing.T) {
	for _, plat := range Platforms() {
		e, err := NewPlatform(plat, mustSim(t, plat, ""))
		if err != nil {
			t.Fatal(err)
		}

		srv := httptest.NewServer(web.Handler(e, "/regs/"))

		for _, path := range []string{"/regs/", "/regs/api/meta", "/regs/api/summary", "/regs/api/access",
			"/regs/api/read?p=" + e.Peripherals()[0].Name} {
			res, err := srv.Client().Get(srv.URL + path)
			if err != nil || res.StatusCode != 200 {
				t.Fatalf("%s GET %s: %v %v", plat, path, err, res.Status)
			}
		}

		res, _ := srv.Client().Post(srv.URL+"/regs/api/read", "text/plain", nil)
		if res.StatusCode != 405 {
			t.Fatalf("POST should be rejected, got %d", res.StatusCode)
		}

		srv.Close()
	}
}

func TestIMX6ULVariants(t *testing.T) {
	for _, tc := range []struct {
		fam  string
		uart uint64 // UART8 base, 0 if absent
		enet uint64 // ENET1 clock gate register
	}{
		{"UL", 0x02024000, database.CCMCCGR0 + 3*4},
		{"ULL", 0x02288000, database.CCMCCGR0 + 0*4},
		{"ULZ", 0, 0},
	} {
		e, err := NewPlatform("arm", mustSim(t, "arm", tc.fam))
		if err != nil {
			t.Fatal(err)
		}

		uart := byName(e, "UART8")
		s, err := e.Read("UART8")
		if err != nil {
			t.Fatal(err)
		}
		if tc.uart == 0 && s.Accessible || tc.uart != 0 && uart.Base != tc.uart {
			t.Errorf("%s: UART8 base %#x accessible=%v, want %#x", tc.fam, uart.Base, s.Accessible, tc.uart)
		}

		if tc.enet != 0 && byName(e, "ENET1").Conds[0].Addr != tc.enet {
			t.Errorf("%s: ENET1 gate %#x, want %#x", tc.fam, byName(e, "ENET1").Conds[0].Addr, tc.enet)
		}

		n := 0
		for _, p := range e.Peripherals() {
			if p.Name == "UART8" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d UART8 variants listed", tc.fam, n)
		}
	}
}

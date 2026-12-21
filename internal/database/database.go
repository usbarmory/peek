// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package database implements parsing and validation of the peek
// register database format (*.regs files).
//
// The format describes register blocks, registers, bit fields and their
// meaning, as well as the safety preconditions under which a block can be
// accessed, see the repository README for its syntax.
package database

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

// Address spaces.
const (
	SpaceMMIO  = ""      // memory mapped I/O (base + offset)
	SpaceIO    = "io"    // x86 I/O ports (base + offset)
	SpaceMSR   = "msr"   // x86 model specific registers (offset = MSR index)
	SpaceCPUID = "cpuid" // x86 CPUID leaf/subleaf output register
	SpaceCP    = "cp"    // named CPU register (CP15, CRn, RFLAGS, ...)
)

// CCM clock gating registers base (i.MX6UL CCM_CCGR0), used to resolve gate=
// conditions.
// CCMCCGR0 is the i.MX6UL CCM_CCGR0 register address, CCGRn.CGm clock gate
// preconditions (gate= attribute) refer to it.
const CCMCCGR0 = 0x020c4068

// Field describes a register bit field.
type Field struct {
	Name  string            `json:"name"`
	Lsb   int               `json:"lsb"`
	Width int               `json:"width"`
	Desc  string            `json:"desc,omitempty"`
	Fmt   string            `json:"fmt,omitempty"`
	Enum  map[string]string `json:"enum,omitempty"`
}

// Register describes a hardware register.
type Register struct {
	Name   string   `json:"name"`
	Desc   string   `json:"desc,omitempty"`
	Space  string   `json:"space,omitempty"`
	Offset uint64   `json:"offset"`
	Addr   uint64   `json:"addr"`
	Sub    uint32   `json:"sub,omitempty"` // CPUID subleaf
	Out    int      `json:"out,omitempty"` // CPUID output (0-3: EAX EBX ECX EDX)
	Width  int      `json:"width"`
	Skip   string   `json:"skip,omitempty"`
	Fmt    string   `json:"fmt,omitempty"`
	Fam    []string `json:"fam,omitempty"`
	Need   []string `json:"need,omitempty"`
	Fields []Field  `json:"fields,omitempty"`
}

// Cond is a precondition that must hold before any register of a peripheral
// is accessed (e.g. its clock gate must be enabled, otherwise the access
// results in a bus fault).
type Cond struct {
	Space   string `json:"space,omitempty"` // "", "msr" or "cp"
	Name    string `json:"name,omitempty"`  // for "cp"
	Addr    uint64 `json:"addr"`
	Mask    uint64 `json:"mask"`
	Value   uint64 `json:"value"`
	NonZero bool   `json:"nonzero,omitempty"`
	Probe   bool   `json:"probe,omitempty"` // value&mask not 0 nor mask
	Desc    string `json:"desc"`
}

// Peripheral describes a register block instance.
type Peripheral struct {
	Name      string      `json:"name"`
	Group     string      `json:"group"`
	Desc      string      `json:"desc,omitempty"`
	Space     string      `json:"space,omitempty"`
	Base      uint64      `json:"base"`
	Fam       []string    `json:"fam,omitempty"`
	Need      []string    `json:"need,omitempty"`
	Conds     []Cond      `json:"conds,omitempty"`
	NoEmu     bool        `json:"noemu,omitempty"`
	PerCPU    bool        `json:"percpu,omitempty"`
	Registers []*Register `json:"registers"`
}

type token struct {
	s      string
	quoted bool
}

// tokenize splits a line on whitespace honouring double quotes, quotes are
// removed from the token text and tokens starting with a quote are flagged.
func tokenize(line string) (toks []token, err error) {
	var cur strings.Builder
	inTok, inQuote, quoted := false, false, false

	flush := func() {
		if inTok {
			toks = append(toks, token{cur.String(), quoted})
		}
		cur.Reset()
		inTok, quoted = false, false
	}

	for _, r := range line {
		switch {
		case inQuote:
			if r == '"' {
				inQuote = false
			} else {
				cur.WriteRune(r)
			}
		case r == '"':
			if !inTok {
				quoted = true
			}
			inTok, inQuote = true, true
		case r == '#' && !inTok:
			flush()
			return
		case r == ' ' || r == '\t':
			flush()
		default:
			inTok = true
			cur.WriteRune(r)
		}
	}

	if inQuote {
		return nil, fmt.Errorf("unterminated quote")
	}

	flush()
	return
}

func parseUint(s string) (uint64, error) {
	return strconv.ParseUint(s, 0, 64)
}

func parseBits(s string) (lsb, width int, err error) {
	if hi, lo, ok := strings.Cut(s, ":"); ok {
		h, err1 := strconv.Atoi(hi)
		l, err2 := strconv.Atoi(lo)
		if err1 != nil || err2 != nil || h < l {
			return 0, 0, fmt.Errorf("invalid bit range %q", s)
		}
		return l, h - l + 1, nil
	}

	b, err := strconv.Atoi(s)
	return b, 1, err
}

func isEnum(t token) (key uint64, label string, ok bool) {
	if t.quoted {
		return
	}

	k, v, found := strings.Cut(t.s, ":")
	if !found || k == "" {
		return
	}

	n, err := parseUint(k)
	if err != nil {
		return
	}

	return n, v, true
}

func parseGate(s string) (c Cond, err error) {
	var n, g int

	if _, err = fmt.Sscanf(s, "CCGR%d.CG%d", &n, &g); err != nil || n > 6 || g > 15 {
		return c, fmt.Errorf("invalid gate %q", s)
	}

	c = Cond{
		Addr:    CCMCCGR0 + uint64(4*n),
		Mask:    3 << (2 * g),
		NonZero: true,
		Desc:    fmt.Sprintf("CCM_CCGR%d CG%d clock gate enabled", n, g),
	}

	return
}

// parseReq parses conditions:
//
//	ADDR:MASK:VALUE          32-bit MMIO
//	msr:INDEX:MASK:VALUE     MSR
//	cp:NAME:MASK:VALUE       named CPU register
//	probe:ADDR:MASK          32-bit MMIO, value&mask must not be 0 or all ones
//	nz:ADDR:MASK             32-bit MMIO, value&mask must not be 0
//	nz:msr:INDEX:MASK        MSR, value&mask must not be 0
//	nz:cp:NAME:MASK          named CPU register, value&mask must not be 0
func parseReq(s string) (c Cond, err error) {
	if rest, ok := strings.CutPrefix(s, "nz:"); ok {
		p := strings.Split(rest, ":")

		switch {
		case len(p) == 2:
			s = p[0] + ":" + p[1] + ":0"
		case len(p) == 3:
			s = p[0] + ":" + p[1] + ":" + p[2] + ":0"
		default:
			return c, fmt.Errorf("invalid req %q", s)
		}

		if c, err = parseReq(s); err != nil {
			return
		}

		c.NonZero = true
		c.Desc = strings.Replace(c.Desc, "== 0x0", "!= 0", 1)

		return
	}

	p := strings.Split(s, ":")

	num := func(i int) uint64 {
		var v uint64
		if err == nil {
			v, err = parseUint(p[i])
		}
		return v
	}

	switch {
	case len(p) == 3 && p[0] == "probe":
		c = Cond{Addr: num(1), Mask: num(2), Probe: true}
		c.Desc = fmt.Sprintf("device present at %#x", c.Addr)
	case len(p) == 4 && p[0] == "msr":
		c = Cond{Space: SpaceMSR, Addr: num(1), Mask: num(2), Value: num(3)}
		c.Desc = fmt.Sprintf("(MSR %#x & %#x) == %#x", c.Addr, c.Mask, c.Value)
	case len(p) == 4 && p[0] == "cp":
		c = Cond{Space: SpaceCP, Name: p[1], Mask: num(2), Value: num(3)}
		c.Desc = fmt.Sprintf("(%s & %#x) == %#x", c.Name, c.Mask, c.Value)
	case len(p) == 3:
		c = Cond{Addr: num(0), Mask: num(1), Value: num(2)}
		c.Desc = fmt.Sprintf("(%#08x & %#x) == %#x", c.Addr, c.Mask, c.Value)
	default:
		err = fmt.Errorf("invalid req %q", s)
	}

	return
}

type parser struct {
	blocks  map[string][]*Register
	periphs []*Peripheral
	cur     []*Register
	curName string
	lastReg []*Register
}

var cpuidOut = map[string]int{"eax": 0, "ebx": 1, "ecx": 2, "edx": 3}

func (p *parser) parseReg(toks []token) (err error) {
	if len(toks) < 3 {
		return fmt.Errorf("short reg line")
	}

	tmpl := &Register{Name: toks[1].s}
	n, stride, start := 1, uint64(0), 0

	switch addr := toks[2].s; {
	case addr == "cp":
		tmpl.Space = SpaceCP
	case strings.HasPrefix(addr, "cpuid:"):
		// cpuid:LEAF:SUBLEAF:REG
		f := strings.Split(addr, ":")
		out, ok := cpuidOut[strings.ToLower(f[len(f)-1])]
		if len(f) != 4 || !ok {
			return fmt.Errorf("invalid cpuid %q", addr)
		}
		var sub uint64
		if tmpl.Offset, err = parseUint(f[1]); err != nil {
			return
		}
		if sub, err = parseUint(f[2]); err != nil {
			return
		}
		tmpl.Space, tmpl.Sub, tmpl.Out, tmpl.Width = SpaceCPUID, uint32(sub), out, 32
	default:
		if tmpl.Offset, err = parseUint(addr); err != nil {
			return
		}
	}

	var desc []string

	for _, t := range toks[3:] {
		k, v, kv := strings.Cut(t.s, "=")

		switch {
		case t.quoted:
			desc = append(desc, t.s)
		case t.s == "w64":
			tmpl.Width = 64
		case t.s == "w32":
			tmpl.Width = 32
		case t.s == "w16":
			tmpl.Width = 16
		case t.s == "w8":
			tmpl.Width = 8
		case kv && k == "n":
			n, err = strconv.Atoi(v)
		case kv && k == "stride":
			stride, err = parseUint(v)
		case kv && k == "start":
			start, err = strconv.Atoi(v)
		case kv && k == "skip":
			tmpl.Skip = v
		case kv && k == "fam":
			tmpl.Fam = strings.Split(v, ",")
		case kv && k == "need":
			tmpl.Need = strings.Split(v, ",")
		case kv && k == "fmt":
			tmpl.Fmt = v
		default:
			return fmt.Errorf("unexpected token %q", t.s)
		}

		if err != nil {
			return
		}
	}

	tmpl.Desc = strings.Join(desc, " ")

	if n > 1 && !strings.Contains(tmpl.Name, "%d") {
		return fmt.Errorf("register array %s needs %%d in name", tmpl.Name)
	}

	p.lastReg = nil

	for i := 0; i < n; i++ {
		r := *tmpl
		idx := start + i

		if strings.Contains(r.Name, "%d") {
			r.Name = fmt.Sprintf(tmpl.Name, idx)
		}

		if len(tmpl.Need) > 0 {
			r.Need = nil
			for _, nd := range tmpl.Need {
				if strings.Contains(nd, "%d") {
					nd = fmt.Sprintf(nd, idx)
				}
				r.Need = append(r.Need, nd)
			}
		}

		s := stride
		if s == 0 && tmpl.Space != SpaceMSR {
			s = 4
		} else if s == 0 {
			s = 1
		}

		r.Offset = tmpl.Offset + uint64(i)*s
		p.cur = append(p.cur, &r)
		p.lastReg = append(p.lastReg, &r)
	}

	return
}

func (p *parser) parseField(toks []token) (err error) {
	if len(p.lastReg) == 0 {
		return fmt.Errorf("field outside register")
	}

	if len(toks) < 2 {
		return fmt.Errorf("short field line")
	}

	f := Field{Name: toks[0].s}
	count, xstart, xstride := 1, 0, 0

	if f.Lsb, f.Width, err = parseBits(toks[1].s); err != nil {
		return
	}

	var desc []string

	for _, t := range toks[2:] {
		k, v, kv := strings.Cut(t.s, "=")

		if key, label, ok := isEnum(t); ok {
			if f.Enum == nil {
				f.Enum = make(map[string]string)
			}
			f.Enum[strconv.FormatUint(key, 10)] = label
			continue
		}

		switch {
		case t.quoted:
			desc = append(desc, t.s)
		case kv && k == "fmt":
			f.Fmt = v
		case kv && k == "x":
			count, err = strconv.Atoi(v)
		case kv && k == "xstart":
			xstart, err = strconv.Atoi(v)
		case kv && k == "xstride":
			xstride, err = strconv.Atoi(v)
		default:
			return fmt.Errorf("unexpected token %q", t.s)
		}

		if err != nil {
			return
		}
	}

	f.Desc = strings.Join(desc, " ")

	if xstride == 0 {
		xstride = f.Width
	}

	var fields []Field

	if count > 1 || strings.Contains(f.Name, "%d") {
		for i := 0; i < count; i++ {
			ff := f
			ff.Name = fmt.Sprintf(f.Name, xstart+i)
			ff.Lsb = f.Lsb + i*xstride
			fields = append(fields, ff)
		}
	} else {
		fields = []Field{f}
	}

	// fields following an expanded register array apply to all elements
	for _, r := range p.lastReg {
		r.Fields = append(r.Fields, fields...)
	}

	return
}

func (p *parser) parsePeriph(toks []token) (err error) {
	if len(toks) < 4 {
		return fmt.Errorf("short periph line")
	}

	ph := &Peripheral{Name: toks[1].s}

	if ph.Base, err = parseUint(toks[2].s); err != nil {
		return
	}

	block, ok := p.blocks[toks[3].s]

	if !ok {
		return fmt.Errorf("unknown block %q", toks[3].s)
	}

	var desc []string

	for _, t := range toks[4:] {
		k, v, kv := strings.Cut(t.s, "=")

		switch {
		case t.quoted:
			desc = append(desc, t.s)
		case kv && k == "group":
			ph.Group = v
		case kv && k == "fam":
			ph.Fam = strings.Split(v, ",")
		case kv && k == "need":
			ph.Need = strings.Split(v, ",")
		case kv && k == "space":
			if v != SpaceIO && v != SpaceMSR && v != "mmio" {
				return fmt.Errorf("invalid space %q", v)
			}
			if v != "mmio" {
				ph.Space = v
			}
		case kv && k == "emu" && v == "no":
			ph.NoEmu = true
		case t.s == "percpu":
			ph.PerCPU = true
		case kv && k == "gate":
			for _, g := range strings.Split(v, ",") {
				var c Cond
				if c, err = parseGate(g); err != nil {
					return
				}
				ph.Conds = append(ph.Conds, c)
			}
		case kv && k == "req":
			var c Cond
			if c, err = parseReq(v); err != nil {
				return
			}
			ph.Conds = append(ph.Conds, c)
		default:
			return fmt.Errorf("unexpected token %q", t.s)
		}
	}

	ph.Desc = strings.Join(desc, " ")

	for _, r := range block {
		rr := *r
		rr.Fields = append([]Field(nil), r.Fields...)

		switch rr.Space {
		case SpaceCP, SpaceCPUID:
			rr.Addr = rr.Offset
		default:
			rr.Space = ph.Space
			rr.Addr = ph.Base + rr.Offset
		}

		if rr.Width == 0 {
			rr.Width = 32
			if rr.Space == SpaceMSR {
				rr.Width = 64
			}
		}

		ph.Registers = append(ph.Registers, &rr)
	}

	p.periphs = append(p.periphs, ph)

	return
}

func (p *parser) parse(name, src string) error {
	for n, line := range strings.Split(src, "\n") {
		toks, err := tokenize(line)

		if err == nil && len(toks) > 0 {
			indented := len(line) > 0 && (line[0] == ' ' || line[0] == '\t')

			switch {
			case indented:
				err = p.parseField(toks)
			case toks[0].s == "block" && len(toks) == 2:
				p.curName, p.cur, p.lastReg = toks[1].s, nil, nil
			case toks[0].s == "end":
				if p.curName == "" {
					err = fmt.Errorf("end without block")
				}
				if _, dup := p.blocks[p.curName]; dup {
					err = fmt.Errorf("duplicate block %s", p.curName)
				}
				p.blocks[p.curName] = p.cur
				p.curName, p.cur, p.lastReg = "", nil, nil
			case toks[0].s == "reg":
				if p.curName == "" {
					err = fmt.Errorf("reg outside block")
				} else {
					err = p.parseReg(toks)
				}
			case toks[0].s == "periph":
				err = p.parsePeriph(toks)
			default:
				err = fmt.Errorf("unknown directive %q", toks[0].s)
			}
		}

		if err != nil {
			return fmt.Errorf("%s:%d: %v", name, n+1, err)
		}
	}

	if p.curName != "" {
		return fmt.Errorf("%s: unterminated block %s", name, p.curName)
	}

	return nil
}

func overlaps(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}

	return false
}

// validate checks database consistency.
func validate(periphs []*Peripheral) error {
	names := map[string][]*Peripheral{}

	for _, ph := range periphs {
		// A peripheral may be declared more than once only for disjoint
		// families, to describe family specific base addresses or
		// preconditions (e.g. i.MX6UL vs i.MX6ULL UART8).
		for _, prev := range names[ph.Name] {
			if len(ph.Fam) == 0 || len(prev.Fam) == 0 || overlaps(ph.Fam, prev.Fam) {
				return fmt.Errorf("duplicate peripheral %s (variants require disjoint fam=)", ph.Name)
			}
		}
		names[ph.Name] = append(names[ph.Name], ph)

		regs := map[string]bool{}
		addrs := map[string]string{}

		for _, r := range ph.Registers {
			if regs[r.Name] {
				return fmt.Errorf("%s: duplicate register %s", ph.Name, r.Name)
			}
			regs[r.Name] = true

			switch r.Width {
			case 8, 16, 32, 64:
			default:
				return fmt.Errorf("%s.%s: invalid width %d", ph.Name, r.Name, r.Width)
			}

			key := r.Space + ":" + r.Name

			switch r.Space {
			case SpaceMMIO, SpaceIO:
				if r.Offset%uint64(r.Width/8) != 0 {
					return fmt.Errorf("%s.%s: misaligned offset", ph.Name, r.Name)
				}
				key = fmt.Sprintf("%s:%#x", r.Space, r.Addr)
			case SpaceMSR:
				key = fmt.Sprintf("msr:%#x", r.Addr)
			case SpaceCPUID:
				key = fmt.Sprintf("cpuid:%#x:%d:%d", r.Addr, r.Sub, r.Out)
			}

			if prev, dup := addrs[key]; dup {
				return fmt.Errorf("%s.%s: same location as %s", ph.Name, r.Name, prev)
			}
			addrs[key] = r.Name

			var used uint64
			fields := map[string]bool{}

			for _, f := range r.Fields {
				if fields[f.Name] {
					return fmt.Errorf("%s.%s: duplicate field %s", ph.Name, r.Name, f.Name)
				}
				fields[f.Name] = true

				if f.Width < 1 || f.Lsb < 0 || f.Lsb+f.Width > r.Width {
					return fmt.Errorf("%s.%s.%s: field outside register", ph.Name, r.Name, f.Name)
				}

				m := ((uint64(1) << f.Width) - 1) << f.Lsb

				if used&m != 0 {
					return fmt.Errorf("%s.%s.%s: overlapping field", ph.Name, r.Name, f.Name)
				}
				used |= m

				for k := range f.Enum {
					v, _ := strconv.ParseUint(k, 10, 64)
					if f.Width < 64 && v >= 1<<f.Width {
						return fmt.Errorf("%s.%s.%s: enum value %d out of range", ph.Name, r.Name, f.Name, v)
					}
				}
			}
		}
	}

	return nil
}

// Load parses register databases in order, blocks defined in earlier file
// systems can be referenced by later ones.
func Load(fsyss ...fs.FS) ([]*Peripheral, error) {
	p := &parser{blocks: make(map[string][]*Register)}

	for _, fsys := range fsyss {
		files, err := fs.Glob(fsys, "*.regs")

		if err != nil {
			return nil, err
		}

		sort.Strings(files)

		for _, name := range files {
			src, err := fs.ReadFile(fsys, name)

			if err != nil {
				return nil, err
			}

			if err = p.parse(name, string(src)); err != nil {
				return nil, err
			}
		}
	}

	return p.periphs, validate(p.periphs)
}

// Common holds register blocks shared by several databases (e.g. 16550 UART),
// it is always loaded first.
//
//go:embed regs/*.regs
var commonFS embed.FS

// Common is the file system of shared register blocks.
var Common, _ = fs.Sub(commonFS, "regs")

// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package explorer

import (
	"fmt"
	"strings"
	"time"
)

// Item is a derived, human readable, system property.
type Item struct {
	Group  string `json:"group"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
	Ref    string `json:"ref,omitempty"` // PERIPH.REG
}

// Summary is the derived system overview.
type Summary struct {
	Platform  string   `json:"platform"`
	SoC       string   `json:"soc,omitempty"`
	Model     string   `json:"model"`
	Family    string   `json:"family"`
	Revision  string   `json:"revision"`
	Native    bool     `json:"native"`
	Simulated bool     `json:"simulated"`
	Info      []string `json:"info,omitempty"`
	CPU       string   `json:"cpu,omitempty"`
	Items     []Item   `json:"items"`
	Time      int64    `json:"time"`
}

// Summarizer collects derived items, register reads honour all safety
// checks.
type Summarizer struct {
	E     *Explorer
	items []Item
}

// Add appends a derived item.
func (s *Summarizer) Add(group, label, value, detail, ref string) {
	s.items = append(s.items, Item{group, label, value, detail, ref})
}

// R reads a 32-bit register.
func (s *Summarizer) R(p, reg string) (uint32, bool) {
	v, ok := s.E.reg(p, reg)
	return uint32(v), ok
}

// R64 reads a register.
func (s *Summarizer) R64(p, reg string) (uint64, bool) {
	return s.E.reg(p, reg)
}

func Bits(v uint32, lsb, width int) uint32 {
	return (v >> lsb) & (1<<width - 1)
}

func Bits64(v uint64, lsb, width int) uint64 {
	if width >= 64 {
		return v >> lsb
	}
	return (v >> lsb) & (1<<width - 1)
}

func MHz(hz float64) string {
	if hz <= 0 {
		return "off"
	}

	if hz < 1e6 {
		return fmt.Sprintf("%.1f kHz", hz/1e3)
	}

	if hz >= 1e9 {
		return fmt.Sprintf("%.3f GHz", hz/1e9)
	}

	return fmt.Sprintf("%.2f MHz", hz/1e6)
}

func OnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// Summary computes a derived overview of the system state.
func (e *Explorer) Summary() *Summary {
	e.Lock()
	defer e.Unlock()

	s := &Summarizer{E: e}

	if e.plat.Summary != nil {
		e.plat.Summary(s)
	}

	if e.soc != nil && e.soc.Summary != nil {
		e.soc.Summary(s)
	}

	return &Summary{
		Platform:  e.plat.Name,
		SoC:       socName(e.soc),
		Model:     e.Model,
		Family:    e.Family,
		Revision:  e.Revision,
		Native:    e.Native,
		Simulated: e.bus.Simulated(),
		Info:      e.Info,
		CPU:       e.cpu(),
		Items:     s.items,
		Time:      time.Now().UnixNano(),
	}
}

func socName(s *SoC) string {
	if s == nil {
		return ""
	}

	return s.Name
}

func FlagList(v uint64, names map[int]string, order []int) []string {
	var l []string

	for _, b := range order {
		if (v>>b)&1 == 1 {
			l = append(l, names[b])
		}
	}

	return l
}

func OrNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}

// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package database

import (
	"strings"
	"testing"
	"testing/fstest"
)

func load(src string) ([]*Peripheral, error) {
	return Load(Common, fstest.MapFS{"test.regs": {Data: []byte(src)}})
}

func TestLoad(t *testing.T) {
	periphs, err := load(`periph COM1 0x3f8 UART16550 space=io group="Serial" "First serial port"`)

	if err != nil {
		t.Fatal(err)
	}

	if len(periphs) != 1 || periphs[0].Name != "COM1" || len(periphs[0].Registers) == 0 {
		t.Fatalf("unexpected database: %+v", periphs)
	}

	for _, r := range periphs[0].Registers {
		if r.Name == "RBR" && r.Skip == "" {
			t.Error("RBR must be skipped")
		}
	}
}

func TestValidate(t *testing.T) {
	for want, src := range map[string]string{
		"overlapping field": "block B\nreg R 0 w32 \"r\"\n  A 3:0 \"a\"\n  B 4:2 \"b\"\nend\nperiph P 0x1000 B \"p\"",
		"duplicate":         "block B\nreg R 0 w32 \"r\"\nreg R 4 w32 \"r\"\nend\nperiph P 0x1000 B \"p\"",
	} {
		if _, err := load(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q error, got %v", want, err)
		}
	}
}

func TestVariants(t *testing.T) {
	block := "block B\nreg R 0 w32 \"r\"\nend\n"

	if _, err := load(block + "periph P 0x1000 B fam=UL \"p\"\nperiph P 0x2000 B fam=ULL,ULZ \"p\""); err != nil {
		t.Errorf("disjoint variants rejected: %v", err)
	}

	for _, src := range []string{
		"periph P 0x1000 B fam=UL,ULL \"p\"\nperiph P 0x2000 B fam=ULL \"p\"",
		"periph P 0x1000 B \"p\"\nperiph P 0x2000 B fam=ULL \"p\"",
	} {
		if _, err := load(block + src); err == nil || !strings.Contains(err.Error(), "duplicate peripheral") {
			t.Errorf("overlapping variants accepted: %v", err)
		}
	}
}

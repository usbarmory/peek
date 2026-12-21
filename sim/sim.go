// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package sim implements simulated buses for every supported platform, to
// develop and test the register explorer on hosted operating systems.
//
// The simulations are strict: as on real hardware, an access to a location
// which is not modeled, or to a register which does not exist on the
// simulated variant, panics (as a trap would), so that tests verify that
// the explorer safety preconditions are honored.
package sim

import (
	"fmt"

	"github.com/usbarmory/peek/explorer"
)

type simulator struct {
	variants []string
	fn       func(variant string) explorer.Bus
}

var simulators = map[string]simulator{
	"amd64":   {[]string{"kvm-intel", "kvm-amd-sev", "tcg", "sev-snp"}, x86Sim},
	"arm":     {[]string{"ULL", "UL", "ULZ"}, imx6ulSim},
	"arm64":   {[]string{"imx8mp", "cortex-a72", "cortex-a53-nogic"}, arm64Sim},
	"riscv64": {[]string{"fu540", "rv64imac"}, riscvSim},
	"loong64": {[]string{"ls3a5000", "la464-noiocsr"}, loongSim},
}

// Variants returns the simulated variants of a platform (e.g. "ULL", "UL",
// "ULZ" for "arm"), the first one is the default.
func Variants(platform string) []string {
	return simulators[platform].variants
}

// New returns a simulated bus for a platform variant (e.g. "arm" and "ULZ",
// "amd64" and "kvm-intel"), an empty variant selects the default one.
func New(platform, variant string) (explorer.Bus, error) {
	s, ok := simulators[platform]

	if !ok {
		return nil, fmt.Errorf("no simulator for %q", platform)
	}

	if variant == "" {
		variant = s.variants[0]
	}

	for _, v := range s.variants {
		if v == variant {
			return s.fn(variant), nil
		}
	}

	return nil, fmt.Errorf("unknown %s variant %q, available: %v", platform, variant, s.variants)
}

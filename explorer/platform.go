// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package explorer

import (
	"io/fs"
	"runtime"
	"sort"

	"github.com/usbarmory/peek/internal/database"
)

// Platform describes a supported CPU architecture, it is registered by the
// architecture packages (e.g. peek/amd64, peek/arm).
type Platform struct {
	// Name identifies the platform (e.g. "arm", "amd64").
	Name string
	// Title is a human readable name.
	Title string
	// Arch is the GOARCH this platform is selected by default.
	Arch string
	// DB holds the CPU architecture *.regs register database files.
	DB fs.FS
	// Bus is the bare metal bus, it is nil on hosted targets.
	Bus Bus

	// Detect identifies the running hardware, it may only use accesses
	// which are safe on every member of the platform.
	Detect func(e *Explorer)
	// Allow performs platform specific access checks for a peripheral.
	Allow func(e *Explorer, p *database.Peripheral) (ok bool, reason string)
	// Need evaluates a need= capability token.
	Need func(e *Explorer, token string) bool
	// CPU returns an identifier of the processor executing the caller,
	// for per-CPU registers on SMP systems (optional).
	CPU func(e *Explorer) string
	// Summary computes derived system information.
	Summary func(s *Summarizer)
}

// SoC describes System-on-Chip specific register blocks, registered by the
// SoC packages (e.g. peek/soc/nxp/imx6ul) which are imported only
// when the board or SoC build tag is set (e.g. usbarmory, imx8mpevk,
// sifive_u, virt_loong64) as memory mapped blocks are SoC specific and
// accessing them on another SoC might fault.
type SoC struct {
	// Name identifies the SoC (e.g. "imx6ul").
	Name string
	// Title is a human readable name.
	Title string
	// Arch is the platform (GOARCH) this SoC belongs to.
	Arch string
	// Tags lists the build tags selecting this SoC (informational).
	Tags []string
	// DB holds the *.regs register database files.
	DB []fs.FS

	// Detect, Allow and Summary complement the platform ones.
	Detect  func(e *Explorer)
	Allow   func(e *Explorer, p *database.Peripheral) (ok bool, reason string)
	Summary func(s *Summarizer)
}

var (
	platforms = map[string]*Platform{}
	socs      = map[string]*SoC{}
)

// Register adds a platform, it is meant to be called by architecture
// packages at initialization (e.g. `var _ = explorer.Register(...)`).
func Register(p *Platform) bool {
	platforms[p.Name] = p
	return true
}

// RegisterSoC adds a SoC, it is meant to be called by SoC packages at
// initialization.
func RegisterSoC(s *SoC) bool {
	socs[s.Name] = s
	return true
}

// Platforms returns the names of the registered platforms.
func Platforms() (names []string) {
	for n := range platforms {
		names = append(names, n)
	}

	sort.Strings(names)

	return
}

// GetPlatform returns a registered platform by name.
func GetPlatform(name string) *Platform {
	return platforms[name]
}

// SoCs returns the names of the registered SoCs for a platform.
func SoCs(platform string) (names []string) {
	for n, s := range socs {
		if s.Arch == platform {
			names = append(names, n)
		}
	}

	sort.Strings(names)

	return
}

// Sub returns the subtree of a file system, it panics on error and is meant
// to be used on embedded register databases.
func Sub(fsys fs.FS, dir string) fs.FS {
	s, err := fs.Sub(fsys, dir)

	if err != nil {
		panic(err)
	}

	return s
}

func defaultPlatform() *Platform {
	for _, p := range platforms {
		if p.Arch == runtime.GOARCH {
			return p
		}
	}

	if len(platforms) == 1 {
		for _, p := range platforms {
			return p
		}
	}

	return nil
}

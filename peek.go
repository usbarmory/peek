// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package peek implements a live, read-only, web based explorer of
// hardware registers, showing their name, description, real time value and
// meaning.
//
// Importing this package selects the register databases for the target:
// CPU architecture registers are selected by GOARCH while System-on-Chip
// peripherals are selected by board or SoC build tags, as memory mapped
// blocks are SoC specific and accessing them on another SoC might fault:
//
//	GOARCH   CPU package  build tags                  SoC package
//	amd64    amd64        -                           -
//	arm      arm          usbarmory, mx6ullevk, imx6ul  soc/nxp/imx6ul
//	arm64    arm64        imx8mpevk, imx8mp           soc/nxp/imx8mp
//	riscv64  riscv64      sifive_u, fu540             soc/sifive/fu540
//	loong64  loong64      virt_loong64, ls3a5000      soc/loongson/ls3a5000
//
// Registers whose read has side effects are never accessed and no register
// is ever written, see package explorer for the enforced safety rules.
//
// This package is designed for, but not limited to, use with `GOOS=tamago`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago. On hosted operating systems the
// hardware is simulated (see package sim).
package peek

import (
	"net/http"
	"strings"
	"sync"

	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/web"
)

var (
	defaultOnce     sync.Once
	defaultExplorer *explorer.Explorer
	defaultErr      error

	// defaultBus is nil to select the bare metal bus, it is overridden
	// with a simulation on hosted operating systems.
	defaultBus explorer.Bus
)

// Default returns the package wide explorer for the running target, using
// the bare metal bus under `GOOS=tamago` and a simulated one otherwise.
func Default() (*explorer.Explorer, error) {
	defaultOnce.Do(func() {
		defaultExplorer, defaultErr = explorer.New(defaultBus)
	})

	return defaultExplorer, defaultErr
}

// Handler returns the web interface handler of the default explorer, serving
// under prefix (e.g. "/regs/"), or an error if the running target is not
// supported.
func Handler(prefix string) (http.Handler, error) {
	e, err := Default()

	if err != nil {
		return nil, err
	}

	return web.Handler(e, prefix), nil
}

// Mount mounts the web interface on mux (http.DefaultServeMux when nil)
// under prefix (e.g. "/regs/"), on unsupported targets nothing is mounted
// and an error is returned.
func Mount(mux *http.ServeMux, prefix string) error {
	if mux == nil {
		mux = http.DefaultServeMux
	}

	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	h, err := Handler(prefix)

	if err != nil {
		return err
	}

	mux.Handle(prefix, h)

	return nil
}

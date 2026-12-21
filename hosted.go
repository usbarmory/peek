// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !tamago

package peek

import (
	"runtime"

	"github.com/usbarmory/peek/sim"

	// on hosted operating systems all platforms are simulated
	_ "github.com/usbarmory/peek/amd64"
	_ "github.com/usbarmory/peek/arm"
	_ "github.com/usbarmory/peek/arm64"
	_ "github.com/usbarmory/peek/loong64"
	_ "github.com/usbarmory/peek/riscv64"
	_ "github.com/usbarmory/peek/soc/loongson/ls3a5000"
	_ "github.com/usbarmory/peek/soc/nxp/imx6ul"
	_ "github.com/usbarmory/peek/soc/nxp/imx8mp"
	_ "github.com/usbarmory/peek/soc/sifive/fu540"
)

func init() {
	// simulate the host architecture
	defaultBus, _ = sim.New(runtime.GOARCH, "")
}

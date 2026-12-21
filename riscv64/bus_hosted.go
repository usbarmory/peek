// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !(tamago && riscv64)

package riscv64

import (
	"github.com/usbarmory/peek/explorer"
)

// hwBus is not available on this target, use a simulated bus.
var hwBus explorer.Bus

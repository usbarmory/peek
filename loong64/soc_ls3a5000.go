// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// SoC peripherals are only selected with a matching board or SoC build tag,
// as accessing another SoC address map might fault.

//go:build tamago && (virt_loong64 || ls3a5000)

package loong64

import (
	_ "github.com/usbarmory/peek/soc/loongson/ls3a5000"
)

// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// SoC peripherals are only selected with a matching board or SoC build tag,
// as accessing another SoC address map might fault.

//go:build tamago && (usbarmory || mx6ullevk || imx6ul)

package arm

import (
	_ "github.com/usbarmory/peek/soc/nxp/imx6ul"
)

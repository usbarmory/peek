// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package nxp provides register blocks of NXP i.MX IP shared across SoC
// families.
package nxp

import (
	"embed"

	"github.com/usbarmory/peek/explorer"
)

//go:embed regs/*.regs
var regsFS embed.FS

// DB is the shared NXP register blocks database.
var DB = explorer.Sub(regsFS, "regs")

Bare metal Go register explorer
===============================

peek | https://github.com/usbarmory/peek  
Copyright (c) The peek authors. All Rights Reserved.

Andrea Barisani  
andrea@inversepath.com

Introduction
============

This project implements a live web based explorer of hardware register maps for
targets running in bare metal Go unikernels using the
[TamaGo](https://github.com/usbarmory/tamago) framework.

As in the classic `PEEK`/`POKE` pair, it only ever peeks, registers are read
when it is safe to do so and never written.

![peek screenshot](screenshots/peek.jpeg)
![peek animation](screenshots/peek.gif)

Every register is shown with its name and description, its real time value
and the meaning of each bit field, a system overview (clocks, privilege level,
memory layout, timers, security state) is also derived from register values.

Usage
=====

Any [TamaGo](https://github.com/usbarmory/tamago) unikernel can import peek as
follows:

```go
import "github.com/usbarmory/peek"

// register explorer at http(s)://<target>/regs/
peek.Mount(nil, "/regs/")
```

The CPU architecture is automatically detected at import, System-on-Chip
peripherals are selected according to TamaGo board or SoC build tags.

Only registers that can be read without side effects are ever accessed, no
register is ever written.

Simulated runs are supported under hosted operating systems using regular Go
(see _Demo_).

> [!WARNING]
> Exposing CPU, fuse and memory layout information over HTTP is an
> information disclosure, the web interface should only be mounted on
> debugging/development builds or behind authentication.

Documentation
=============

[![Go Reference](https://pkg.go.dev/badge/github.com/usbarmory/peek.svg)](https://pkg.go.dev/github.com/usbarmory/peek)

The package API documentation can be found on
[pkg.go.dev](https://pkg.go.dev/github.com/usbarmory/peek).

All TamaGo architectures are supported (`amd64`, `arm`, `arm64`, `riscv64`, `loong64`)                                  | CPU architecture register databases and bare metal buses |
| `soc/nxp/imx6ul`, `soc/nxp/imx8mp`, `soc/sifive/fu540`, `soc/loongson/ls3a5000` | SoC register databases |

Supported architectures
=======================

Most [TamaGo](https://github.com/usbarmory/tamago) targets are supported,
board/SoC specific build tags (e.g. `usbarmory`, `imx6ul`) lead to more
detailed SoC specific information while generic ones (e.g. `arm`) lead to
generic CPU architecture information.

| CPU              | CPU package                                                    | Build tags                            |
|------------------|----------------------------------------------------------------|---------------------------------------|
| AMD/Intel 64-bit | [amd64](https://github.com/usbarmory/peek/tree/main/amd64)     | `amd64`                               |
| ARMv8-A          | [arm64](https://github.com/usbarmory/peek/tree/main/arm64)     | `imx8mpevk`, `imx8mp`, `arm64`        |
| ARMV7-A          | [arm](https://github.com/usbarmory/peek/tree/main/arm)         | `usbarmory`, `mx6ullevk`, `arm`       |
| RISCV-V (RV64)   | [riscv64](https://github.com/usbarmory/peek/tree/main/riscv64) | `sifive_u`, `fu540`, `riscv64`        |
| LoongArch64      | [loong64](https://github.com/usbarmory/peek/tree/main/loong64) | `virt_loong64`, `ls3a5000`, `loong64` |

Building
========

The package can be imported in any
[TamaGo](https://github.com/usbarmory/tamago) unikernel.

In [tamago-example](https://github.com/usbarmory/tamago-example) register
explorer is available at `/regs/` on the example web server.

For other applications either import the package for the default explorer or
build a custom one:

```go
import (
	"net/http"
	"runtime"

	_ "github.com/usbarmory/peek"
	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/web"
)

e, _ := explorer.NewWith(runtime.GOARCH, "none", nil)
http.Handle("/regs/", web.Handler(e, "/regs/"))
```

Demo
====

On hosted operating systems all platforms are simulated, the `peek-demo`
command serves the web interface for any supported variant:

```sh
go run ./cmd/peek-demo -platform amd64   -variant kvm-intel   # kvm-amd-sev, tcg, sev-snp
go run ./cmd/peek-demo -platform arm     -variant ULL         # UL, ULZ
go run ./cmd/peek-demo -platform arm64   -variant imx8mp      # cortex-a72, cortex-a53-nogic
go run ./cmd/peek-demo -platform riscv64 -variant fu540       # rv64imac
go run ./cmd/peek-demo -platform loong64 -variant ls3a5000    # la464-noiocsr
```

Register database
=================

The register databases are text files (`*.regs`) embedded in the package
they describe:

```
internal/database/regs/   shared blocks (16550 UART)
<arch>/regs/              CPU architecture registers
soc/nxp/regs/             NXP IP shared across i.MX families (UART, GPIO, I²C, ECSPI, WDOG, uSDHC, SNVS)
soc/<vendor>/<soc>/regs/  SoC registers
```

Example:

```
reg IA32_PAT 0x277 need=pat "Page attribute table"
  PA%d 2:0 "PAT entry memory type" x=8 xstride=8 0:"UC" 1:"WC" 4:"WT" 5:"WP" 6:"WB" 7:"UC-"
periph UART1 0x30860000 UART group="Serial" req=nz:0x30384490:0x3 "UART 1"
```

* **Locations**: MMIO offset, `cp` (named CPU register) or
  `cpuid:LEAF:SUB:REG`, blocks can set `space=io` (x86 I/O ports, LoongArch
  IOCSR) or `space=msr`.
* **Widths**: `w8`, `w16`, `w32`, `w64`.
* **Arrays**: `n=`, `stride=`, `start=` for registers, `x=`, `xstart=`,
  `xstride=` for fields.
* **Gating**: `need=a,b|c`, `req=` (`ADDR:MASK:VAL`, `nz:`, `msr:`, `cp:`,
  `probe:`), `gate=CCGRn.CGm`, `fam=`, `emu=no`, `percpu`.
* **Formats**: enumerations (`N:"label"`), `div`, `lin:OFF:STEP:UNIT`,
  `inv:K:UNIT`, `hex`, `dec`, `ascii`.

The arm64, riscv64 and loong64 system register accessors (one instruction per
register) are generated with `tools/gen_sysregs.py`.

License
=======

peek | https://github.com/usbarmory/peek  
Copyright (c) The peek authors. All Rights Reserved.

These source files are distributed under the BSD-style license found in the
[LICENSE](https://github.com/usbarmory/peek/blob/main/LICENSE) file.

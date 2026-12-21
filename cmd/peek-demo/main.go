// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Host demo of the TamaGo register explorer against a simulated platform.
//
//	go run ./cmd/peek-demo -platform amd64 -variant kvm-intel
//	go run ./cmd/peek-demo -platform arm -variant ULZ
//	go run ./cmd/peek-demo -platform arm64 -variant imx8mp
//	go run ./cmd/peek-demo -platform riscv64 -variant fu540
//	go run ./cmd/peek-demo -platform loong64 -variant ls3a5000
package main

import (
	"flag"
	"log"
	"net/http"

	_ "github.com/usbarmory/peek"
	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/sim"
	"github.com/usbarmory/peek/web"
)

const variants = `
	amd64:   kvm-intel kvm-amd-sev tcg sev-snp
	arm:     ULL UL ULZ
	arm64:   imx8mp cortex-a72 cortex-a53-nogic
	riscv64: fu540 rv64imac
	loong64: ls3a5000 la464-noiocsr
`

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	platform := flag.String("platform", "amd64", "platform: amd64, arm, arm64, riscv64, loong64")
	variant := flag.String("variant", "", "simulated variant (default: first of the platform)" + variants)
	flag.Parse()

	if *variant == "" {
		*variant = sim.Variants(*platform)[0]
	}

	bus, err := sim.New(*platform, *variant)

	if err != nil {
		log.Fatal(err)
	}

	e, err := explorer.NewPlatform(*platform, bus)

	if err != nil {
		log.Fatal(err)
	}

	http.Handle("/regs/", web.Handler(e, "/regs/"))
	http.Handle("/{$}", http.RedirectHandler("/regs/", http.StatusFound))

	log.Printf("simulated %s (%s) register explorer at http://%s/regs/", e.Model, *variant, *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

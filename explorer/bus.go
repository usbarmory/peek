// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package explorer

// Bus abstracts register access, allowing the explorer to run on real
// hardware (GOOS=tamago) or against a simulated platform on a host.
//
// The explorer only calls methods relevant to the platform register
// database, after all safety preconditions have been verified.
type Bus interface {
	// ReadMMIO performs a single memory mapped read of width bits.
	ReadMMIO(addr uint64, width int) uint64
	// ReadIO performs a single x86 port read of width bits.
	ReadIO(port uint16, width int) uint64
	// ReadMSR reads an x86 model specific register.
	ReadMSR(index uint32) uint64
	// CPUID executes the x86 CPUID instruction.
	CPUID(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)
	// ReadCPU reads a named CPU register (e.g. CP15 or control registers).
	ReadCPU(name string) (val uint64, ok bool)
	// Simulated reports whether values are simulated.
	Simulated() bool
}

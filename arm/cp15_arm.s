// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build tamago && arm

// All functions below only read coprocessor state (MRC/MRS), they are
// accessible from PL1 in both Secure and Non-secure worlds.

// func read32(addr uint32) uint32
TEXT ·read32(SB),$0-8
	MOVW	addr+0(FP), R0
	MOVW	(R0), R1
	MOVW	R1, ret+4(FP)
	RET

// func read16(addr uint32) uint16
TEXT ·read16(SB),$0-6
	MOVW	addr+0(FP), R0
	MOVHU	(R0), R1
	MOVH	R1, ret+4(FP)
	RET

// func read_cpsr() uint32
TEXT ·read_cpsr(SB),$0-4
	WORD	$0xe10f0000 // mrs r0, CPSR
	MOVW	R0, ret+0(FP)
	RET

// func read_midr() uint32
TEXT ·read_midr(SB),$0-4
	MRC	15, 0, R0, C0, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_ctr() uint32
TEXT ·read_ctr(SB),$0-4
	MRC	15, 0, R0, C0, C0, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_mpidr() uint32
TEXT ·read_mpidr(SB),$0-4
	MRC	15, 0, R0, C0, C0, 5
	MOVW	R0, ret+0(FP)
	RET

// func read_revidr() uint32
TEXT ·read_revidr(SB),$0-4
	MRC	15, 0, R0, C0, C0, 6
	MOVW	R0, ret+0(FP)
	RET

// func read_id_pfr0() uint32
TEXT ·read_id_pfr0(SB),$0-4
	MRC	15, 0, R0, C0, C1, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_id_pfr1() uint32
TEXT ·read_id_pfr1(SB),$0-4
	MRC	15, 0, R0, C0, C1, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_id_dfr0() uint32
TEXT ·read_id_dfr0(SB),$0-4
	MRC	15, 0, R0, C0, C1, 2
	MOVW	R0, ret+0(FP)
	RET

// func read_id_mmfr0() uint32
TEXT ·read_id_mmfr0(SB),$0-4
	MRC	15, 0, R0, C0, C1, 4
	MOVW	R0, ret+0(FP)
	RET

// func read_id_isar0() uint32
TEXT ·read_id_isar0(SB),$0-4
	MRC	15, 0, R0, C0, C2, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_clidr() uint32
TEXT ·read_clidr(SB),$0-4
	MRC	15, 1, R0, C0, C0, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_sctlr() uint32
TEXT ·read_sctlr(SB),$0-4
	MRC	15, 0, R0, C1, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_actlr() uint32
TEXT ·read_actlr(SB),$0-4
	MRC	15, 0, R0, C1, C0, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_cpacr() uint32
TEXT ·read_cpacr(SB),$0-4
	MRC	15, 0, R0, C1, C0, 2
	MOVW	R0, ret+0(FP)
	RET

// func read_nsacr() uint32
TEXT ·read_nsacr(SB),$0-4
	MRC	15, 0, R0, C1, C1, 2
	MOVW	R0, ret+0(FP)
	RET

// func read_ttbr0() uint32
TEXT ·read_ttbr0(SB),$0-4
	MRC	15, 0, R0, C2, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_ttbr1() uint32
TEXT ·read_ttbr1(SB),$0-4
	MRC	15, 0, R0, C2, C0, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_ttbcr() uint32
TEXT ·read_ttbcr(SB),$0-4
	MRC	15, 0, R0, C2, C0, 2
	MOVW	R0, ret+0(FP)
	RET

// func read_dacr() uint32
TEXT ·read_dacr(SB),$0-4
	MRC	15, 0, R0, C3, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_dfsr() uint32
TEXT ·read_dfsr(SB),$0-4
	MRC	15, 0, R0, C5, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_ifsr() uint32
TEXT ·read_ifsr(SB),$0-4
	MRC	15, 0, R0, C5, C0, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_dfar() uint32
TEXT ·read_dfar(SB),$0-4
	MRC	15, 0, R0, C6, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_ifar() uint32
TEXT ·read_ifar(SB),$0-4
	MRC	15, 0, R0, C6, C0, 2
	MOVW	R0, ret+0(FP)
	RET

// func read_vbar() uint32
TEXT ·read_vbar(SB),$0-4
	MRC	15, 0, R0, C12, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_cbar() uint32
TEXT ·read_cbar(SB),$0-4
	MRC	15, 4, R0, C15, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_cntfrq() uint32
TEXT ·read_cntfrq(SB),$0-4
	MRC	15, 0, R0, C14, C0, 0
	MOVW	R0, ret+0(FP)
	RET

// func read_cntp_ctl() uint32
TEXT ·read_cntp_ctl(SB),$0-4
	MRC	15, 0, R0, C14, C2, 1
	MOVW	R0, ret+0(FP)
	RET

// func read_cntpct() (lo uint32, hi uint32)
TEXT ·read_cntpct(SB),$0-8
	WORD	$0xf57ff06f // isb sy
	WORD	$0xec510f0e // mrrc p15, 0, r0, r1, c14
	MOVW	R0, lo+0(FP)
	MOVW	R1, hi+4(FP)
	RET

// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build tamago

// Every function performs a single read-only access. Privileged instructions
// are encoded explicitly to avoid assembler support differences.

// func mmio8(addr uint64) uint8
TEXT ·mmio8(SB),$0-9
	MOVQ	addr+0(FP), AX
	MOVB	(AX), BX
	MOVB	BX, ret+8(FP)
	RET

// func mmio16(addr uint64) uint16
TEXT ·mmio16(SB),$0-10
	MOVQ	addr+0(FP), AX
	MOVW	(AX), BX
	MOVW	BX, ret+8(FP)
	RET

// func mmio32(addr uint64) uint32
TEXT ·mmio32(SB),$0-12
	MOVQ	addr+0(FP), AX
	MOVL	(AX), BX
	MOVL	BX, ret+8(FP)
	RET

// func mmio64(addr uint64) uint64
TEXT ·mmio64(SB),$0-16
	MOVQ	addr+0(FP), AX
	MOVQ	(AX), BX
	MOVQ	BX, ret+8(FP)
	RET

// func in8(port uint16) uint8
TEXT ·in8(SB),$0-9
	MOVW	port+0(FP), DX
	INB
	MOVB	AL, ret+8(FP)
	RET

// func in16(port uint16) uint16
TEXT ·in16(SB),$0-10
	MOVW	port+0(FP), DX
	INW
	MOVW	AX, ret+8(FP)
	RET

// func in32(port uint16) uint32
TEXT ·in32(SB),$0-12
	MOVW	port+0(FP), DX
	INL
	MOVL	AX, ret+8(FP)
	RET

// func rdmsr(index uint32) uint64
TEXT ·rdmsr(SB),$0-16
	MOVL	index+0(FP), CX
	RDMSR
	SHLQ	$32, DX
	ORQ	DX, AX
	MOVQ	AX, ret+8(FP)
	RET

// func cpuid(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)
TEXT ·cpuid(SB),$0-24
	MOVL	leaf+0(FP), AX
	MOVL	subleaf+4(FP), CX
	CPUID
	MOVL	AX, eax+8(FP)
	MOVL	BX, ebx+12(FP)
	MOVL	CX, ecx+16(FP)
	MOVL	DX, edx+20(FP)
	RET

// func read_rflags() uint64
TEXT ·read_rflags(SB),$0-8
	PUSHFQ
	POPQ	AX
	MOVQ	AX, ret+0(FP)
	RET

// func read_cr0() uint64
TEXT ·read_cr0(SB),$0-8
	BYTE $0x0f; BYTE $0x20; BYTE $0xc0	// mov rax, cr0
	MOVQ	AX, ret+0(FP)
	RET

// func read_cr2() uint64
TEXT ·read_cr2(SB),$0-8
	BYTE $0x0f; BYTE $0x20; BYTE $0xd0	// mov rax, cr2
	MOVQ	AX, ret+0(FP)
	RET

// func read_cr3() uint64
TEXT ·read_cr3(SB),$0-8
	BYTE $0x0f; BYTE $0x20; BYTE $0xd8	// mov rax, cr3
	MOVQ	AX, ret+0(FP)
	RET

// func read_cr4() uint64
TEXT ·read_cr4(SB),$0-8
	BYTE $0x0f; BYTE $0x20; BYTE $0xe0	// mov rax, cr4
	MOVQ	AX, ret+0(FP)
	RET

// func read_cr8() uint64
TEXT ·read_cr8(SB),$0-8
	BYTE $0x44; BYTE $0x0f; BYTE $0x20; BYTE $0xc0	// mov rax, cr8
	MOVQ	AX, ret+0(FP)
	RET

// func read_dr7() uint64
TEXT ·read_dr7(SB),$0-8
	BYTE $0x0f; BYTE $0x21; BYTE $0xf8	// mov rax, dr7
	MOVQ	AX, ret+0(FP)
	RET

// func read_xcr0() (val uint64, ok bool)
//
// CR4.OSXSAVE is checked on the same CPU right before XGETBV (which raises #UD
// when clear), as a goroutine might otherwise migrate between check and use
// on SMP systems where application processors differ from the BSP.
TEXT ·read_xcr0(SB),$0-9
	MOVQ	$0, val+0(FP)
	MOVB	$0, ok+8(FP)
	BYTE $0x0f; BYTE $0x20; BYTE $0xe0	// mov rax, cr4
	BTQ	$18, AX
	JCC	noxsave
	XORL	CX, CX
	BYTE $0x0f; BYTE $0x01; BYTE $0xd0	// xgetbv
	SHLQ	$32, DX
	ORQ	DX, AX
	MOVQ	AX, val+0(FP)
	MOVB	$1, ok+8(FP)
noxsave:
	RET

// func sgdt(p *[10]byte)
TEXT ·sgdt(SB),$0-8
	MOVQ	p+0(FP), DI
	BYTE $0x0f; BYTE $0x01; BYTE $0x07	// sgdt [rdi]
	RET

// func sidt(p *[10]byte)
TEXT ·sidt(SB),$0-8
	MOVQ	p+0(FP), DI
	BYTE $0x0f; BYTE $0x01; BYTE $0x0f	// sidt [rdi]
	RET

// func read_tr() uint16
TEXT ·read_tr(SB),$0-2
	XORL	AX, AX
	BYTE $0x0f; BYTE $0x00; BYTE $0xc8	// str eax
	MOVW	AX, ret+0(FP)
	RET

// func read_ldtr() uint16
TEXT ·read_ldtr(SB),$0-2
	XORL	AX, AX
	BYTE $0x0f; BYTE $0x00; BYTE $0xc0	// sldt eax
	MOVW	AX, ret+0(FP)
	RET

// func read_seg(n int) uint16
TEXT ·read_seg(SB),$0-10
	MOVQ	n+0(FP), BX
	XORL	AX, AX
	CMPQ	BX, $0
	JNE	cs
	BYTE $0x8c; BYTE $0xc0	// mov eax, es
	JMP	done
cs:
	CMPQ	BX, $1
	JNE	ss
	BYTE $0x8c; BYTE $0xc8	// mov eax, cs
	JMP	done
ss:
	CMPQ	BX, $2
	JNE	ds
	BYTE $0x8c; BYTE $0xd0	// mov eax, ss
	JMP	done
ds:
	CMPQ	BX, $3
	JNE	fs
	BYTE $0x8c; BYTE $0xd8	// mov eax, ds
	JMP	done
fs:
	CMPQ	BX, $4
	JNE	gs
	BYTE $0x8c; BYTE $0xe0	// mov eax, fs
	JMP	done
gs:
	BYTE $0x8c; BYTE $0xe8	// mov eax, gs
done:
	MOVW	AX, ret+8(FP)
	RET

// func read_tsc() uint64
TEXT ·read_tsc(SB),$0-8
	RDTSC
	SHLQ	$32, DX
	ORQ	DX, AX
	MOVQ	AX, ret+0(FP)
	RET

/*
 * Runs before zImage. The bootloader checks for a zImage header, so this has
 * one. It keeps the power on, stops the watchdog, masks GPIO interrupts, points the display
 * controller (after a cold start already running, showing the logo) at FB_BASE, paints it, and
 * jumps to the real zImage placed right after it.
 * The bootloader (Sbl.bin) jumps here, to 0x32000000, with its MMU and D-cache
 * still on (identity map). Linux wants both off and the caches clean, so that
 * is done first. Position independent.
 */
	.equ FB_BASE,   0x5f000000	/* keep in sync with the DTS */
	.equ FB_W,      1024
	.equ FB_H,      600
	.equ FIMD,      0xf8000000
	.equ WTCON,     0xe2700000
	.equ PS_HOLD,   0xe010e81c
	.equ GPIO,      0xe0200000
	.equ CLK,       0xe0100000

	.syntax unified
	.arch armv7-a
	.arm
	.section .text
	.globl _start
_start:
	.rept 8
	nop
	.endr
	b	go
	.word	0x016f2818		/* zImage magic, offset 0x24 */
	.word	0			/* start */
	.word	image_size		/* end, set by the linker command line */
go:
	mov	r9, r1			/* machine id */
	mov	r10, r2			/* atags */

	/* MMU and caches off. No stores until this is done */
	cpsid	if
	mrc	p15, 0, r11, c1, c0, 0	/* as entered, shown by marker 0 */
	tst	r11, #(1 << 2)
	blne	flush_dcache		/* write the loaded image back to RAM */
	bic	r3, r11, #(1 << 12)	/* I */
	bic	r3, r3, #((1 << 2) | 1)	/* C, M */
	mcr	p15, 0, r3, c1, c0, 0
	isb
	tst	r11, #(1 << 2)
	blne	flush_dcache		/* whatever came in between */
	mov	r3, #0
	mcr	p15, 0, r3, c8, c7, 0	/* TLBs */
	mcr	p15, 0, r3, c7, c5, 0	/* I-cache */
	mcr	p15, 0, r3, c7, c5, 6	/* branch predictor */
	dsb
	isb

	ldr	r0, =PS_HOLD		/* output, high, enabled */
	ldr	r3, [r0]
	orr	r3, r3, #0x300
	orr	r3, r3, #1
	str	r3, [r0]

	ldr	r0, =WTCON
	mov	r3, #0
	str	r3, [r0]

	/*
	 * All GPIO interrupts masked, none pending. A kernel that starts us by
	 * kexec leaves its own enabled. The touch chip's, a level interrupt,
	 * then fires before its driver is there, until Linux switches off the
	 * line all GPIO banks share ("irq 46: nobody cared").
	 */
	ldr	r0, =(GPIO + 0x900)	/* gpa0..gpj4: 22 masks, pending at +0x100 */
	mov	r5, #22
	bl	mask_eints
	ldr	r0, =(GPIO + 0xf00)	/* gph0-3: 4 masks, pending at +0x40 */
	mov	r5, #4
	bl	mask_eints

	/*
	 * Clocks of the display controller. A kernel that starts us by kexec
	 * switched the screen and them off; its registers don't answer without.
	 * The screen then stays dark until Linux's display driver starts.
	 */
	ldr	r0, =CLK
	ldr	r3, [r0, #0x464]	/* CLK_GATE_IP1: FIMD */
	orr	r3, r3, #1
	str	r3, [r0, #0x464]
	ldr	r3, [r0, #0x480]	/* CLK_SRC_MASK0: its pixel clock */
	orr	r3, r3, #(1 << 5)
	str	r3, [r0, #0x480]
	dsb

	/* Four horizontal bands: red, green, blue, grey */
	ldr	r0, =FB_BASE
	adr	r4, colours
	mov	r5, #4
band:	ldr	r3, [r4], #4
	ldr	r6, =(FB_W * FB_H / 4)
px:	str	r3, [r0], #4
	subs	r6, r6, #1
	bne	px
	subs	r5, r5, #1
	bne	band
	dsb

	/* Window 0 = our buffer, windows 1-4 off */
	ldr	r0, =FIMD
	ldr	r3, [r0, #0x34]
	orr	r3, r3, #(0x1f << 10)	/* protect shadow registers */
	str	r3, [r0, #0x34]
	mov	r3, #0
	str	r3, [r0, #0x24]
	str	r3, [r0, #0x28]
	str	r3, [r0, #0x2c]
	str	r3, [r0, #0x30]
	str	r3, [r0, #0x40]		/* top left 0,0 */
	str	r3, [r0, #0x180]	/* no colour map on window 0 */
	ldr	r3, =(((FB_W - 1) << 11) | (FB_H - 1))
	str	r3, [r0, #0x44]
	ldr	r3, =(FB_W * FB_H)
	str	r3, [r0, #0x48]
	ldr	r3, =FB_BASE
	str	r3, [r0, #0xa0]
	ldr	r3, =(FB_BASE + FB_W * FB_H * 4)
	str	r3, [r0, #0xd0]
	ldr	r3, =(FB_W * 4)
	str	r3, [r0, #0x100]
	ldr	r3, =((1 << 15) | (0xb << 2) | 1) /* word swap, 24bpp 888, on */
	str	r3, [r0, #0x20]
	mov	r3, #1			/* channel 0 only, unprotect */
	str	r3, [r0, #0x34]
	dsb

	/* I-cache on (allowed by the boot protocol), so the wait has a sane length */
	mov	r3, #0
	mcr	p15, 0, r3, c7, c5, 0
	dsb
	isb
	mrc	p15, 0, r3, c1, c0, 0
	orr	r3, r3, #(1 << 12)
	mcr	p15, 0, r3, c1, c0, 0
	isb

	/* Leave the bands up for a second or more so they can be seen */
	ldr	r6, =0x40000000
wait:	subs	r6, r6, #1
	bne	wait

	/*
	 * Marker 0: about to enter zImage. Orange if the bootloader left the
	 * MMU or D-cache on, black if not. 1-4 are in the kernel patch
	 */
	ldr	r0, =(FB_BASE + 455 * 4096)
	mov	r3, #0
	tst	r11, #((1 << 2) | 1)
	ldrne	r3, =0x00ff8000
	ldr	r6, =(FB_W * 20)
mark:	str	r3, [r0], #4
	subs	r6, r6, #1
	bne	mark
	dsb

	mov	r0, #0
	mov	r1, r9
	mov	r2, r10
	b	payload

/* r0 first mask register, r5 how many. Clobbers r0, r3-r6 */
mask_eints:
	mov	r3, #0xff
	tst	r0, #0x400		/* 0xf00 has it, 0x900 does not */
	moveq	r4, #0x100
	movne	r4, #0x40
1:	str	r3, [r0]
	str	r3, [r0, r4]		/* write 1 to clear */
	add	r0, r0, #4
	subs	r5, r5, #1
	bne	1b
	dsb
	bx	lr

/* Clean+invalidate all data cache levels by set/way. Clobbers r0-r8, r12 */
flush_dcache:
	dmb
	mrc	p15, 1, r0, c0, c0, 1	/* CLIDR */
	mov	r3, r0, lsr #23
	ands	r3, r3, #(7 << 1)	/* level of coherency * 2 */
	beq	3f
	mov	r12, #0			/* level * 2 */
0:	add	r2, r12, r12, lsr #1
	mov	r1, r0, lsr r2
	and	r1, r1, #7
	cmp	r1, #2			/* data or unified cache here? */
	blt	2f
	mcr	p15, 2, r12, c0, c0, 0	/* CSSELR */
	isb
	mrc	p15, 1, r1, c0, c0, 0	/* CCSIDR */
	and	r2, r1, #7
	add	r2, r2, #4		/* set shift */
	movw	r4, #0x3ff
	and	r4, r4, r1, lsr #3	/* ways - 1 */
	clz	r5, r4			/* way shift */
	movw	r7, #0x7fff
	and	r7, r7, r1, lsr #13	/* sets - 1 */
1:	mov	r6, r4
4:	orr	r8, r12, r6, lsl r5
	orr	r8, r8, r7, lsl r2
	mcr	p15, 0, r8, c7, c14, 2
	subs	r6, r6, #1
	bge	4b
	subs	r7, r7, #1
	bge	1b
2:	add	r12, r12, #2
	cmp	r3, r12
	bgt	0b
3:	mov	r12, #0
	mcr	p15, 2, r12, c0, c0, 0
	dsb
	isb
	bx	lr

colours: .word 0x00ff0000, 0x0000ff00, 0x000000ff, 0x00808080
	.ltorg
	.balign 4096
payload:

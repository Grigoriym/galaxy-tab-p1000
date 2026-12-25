/*
 * Runs before zImage. The bootloader checks for a zImage header, so this has
 * one. It keeps the power on, stops the watchdog, points the display
 * controller (already running, showing the logo) at FB_BASE, paints it, and
 * jumps to the real zImage placed right after it.
 * MMU and D-cache are off here (ARM boot protocol). Position independent.
 */
	.equ FB_BASE,   0x5f000000	/* keep in sync with the DTS */
	.equ FB_W,      1024
	.equ FB_H,      600
	.equ FIMD,      0xf8000000
	.equ WTCON,     0xe2700000
	.equ PS_HOLD,   0xe010e81c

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

	ldr	r0, =PS_HOLD		/* output, high, enabled */
	ldr	r3, [r0]
	orr	r3, r3, #0x300
	orr	r3, r3, #1
	str	r3, [r0]

	ldr	r0, =WTCON
	mov	r3, #0
	str	r3, [r0]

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

	/* Marker 0, black: about to enter zImage. 1-4 are in the kernel patch */
	ldr	r0, =(FB_BASE + 455 * 4096)
	mov	r3, #0
	ldr	r6, =(FB_W * 20)
mark:	str	r3, [r0], #4
	subs	r6, r6, #1
	bne	mark
	dsb

	mov	r0, #0
	mov	r1, r9
	mov	r2, r10
	b	payload

colours: .word 0x00ff0000, 0x0000ff00, 0x000000ff, 0x00808080
	.ltorg
	.balign 4096
payload:

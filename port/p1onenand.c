/*
 * p1onenand FIRST COUNT: write COUNT blocks of the OneNAND, from block FIRST,
 * to stdout. Each 4096-byte page is followed by its 128 spare bytes.
 *
 * Read-only by construction: the only value this ever puts in the chip's
 * command register is 0x0000 (load a page into the chip's buffer). No unlock,
 * no program, no erase, no reset. Leaves if the chip is not the one it knows.
 * The kernel must not have an OneNAND driver at the same time.
 */
#include <asm/unistd.h>
#include <linux/mman.h>
#include <asm/fcntl.h>

typedef unsigned short u16;
typedef unsigned int u32;

#define BASE		0xb0000000u
#define BLOCKS		2048
#define PAGES		64
#define MAIN		4096
#define SPARE		128

/* Byte offsets, as in linux/mtd/onenand_regs.h */
#define DATARAM		0x00400
#define SPARERAM	0x10020
#define MANUFACTURER	0x1e000
#define DEVICE		0x1e002
#define VERSION		0x1e004
#define NUM_BUFFERS	0x1e00a
#define START_ADDR1	0x1e200
#define START_ADDR2	0x1e202
#define START_ADDR8	0x1e20e
#define START_BUFFER	0x1e400
#define COMMAND		0x1e440
#define SYS_CFG1	0x1e442
#define CTRL_STATUS	0x1e480
#define INTERRUPT	0x1e482
#define ECC_STATUS	0x1fe00

static u32 out[(MAIN + SPARE) / 4 * PAGES];
static volatile unsigned char *chip;

static long sys(long n, long a, long b, long c, long d, long e, long f)
{
	register long r7 asm("r7") = n;
	register long r0 asm("r0") = a;
	register long r1 asm("r1") = b;
	register long r2 asm("r2") = c;
	register long r3 asm("r3") = d;
	register long r4 asm("r4") = e;
	register long r5 asm("r5") = f;

	asm volatile("svc 0" : "+r"(r0) : "r"(r7), "r"(r1), "r"(r2), "r"(r3),
		     "r"(r4), "r"(r5) : "memory", "cc");
	return r0;
}

static void say(const char *what, u32 v)
{
	char num[] = " 00000000\n";
	int len = 0, i;

	while (what[len])
		len++;
	for (i = 8; i; i--, v >>= 4)
		num[i] = "0123456789abcdef"[v & 15];
	sys(__NR_write, 2, (long)what, len, 0, 0, 0);
	sys(__NR_write, 2, (long)num, 10, 0, 0, 0);
}

static void die(const char *what, u32 v)
{
	say(what, v);
	sys(__NR_exit, 1, 0, 0, 0, 0, 0);
}

static u16 get(u32 reg)
{
	return *(volatile u16 *)(chip + reg);
}

static void set(u32 reg, u16 v)
{
	*(volatile u16 *)(chip + reg) = v;
	asm volatile("dsb" : : : "memory");
}

static u32 number(const char *s)
{
	u32 v = 0;

	if (!*s)
		die("bad number", 0);
	for (; *s; s++) {
		if (*s < '0' || *s > '9' || v > BLOCKS)
			die("bad number", 0);
		v = v * 10 + *s - '0';
	}
	return v;
}

/* Returns 1 if the chip could not correct the page */
static int load(u32 block, u32 page)
{
	u32 tries, i, ecc, bad = 0;
	u16 irq = 0;

	set(START_ADDR1, block);
	set(START_ADDR2, 0);
	set(START_ADDR8, page << 2);
	set(START_BUFFER, 8 << 8);	/* DataRAM 0, whole page */
	set(INTERRUPT, 0);
	set(COMMAND, 0x0000);

	for (tries = 0; tries < 1000000; tries++) {
		irq = get(INTERRUPT);
		if ((irq & 0x8080) == 0x8080)
			break;
	}
	if ((irq & 0x8080) != 0x8080)
		die("timeout, block<<8|page", block << 8 | page);
	if (get(CTRL_STATUS) & 0x0400)
		bad = 1;
	for (i = 0; i < 4; i++) {
		ecc = get(ECC_STATUS + i * 2);
		if (ecc & 0x1010)
			bad = 1;
	}
	return bad;
}

__attribute__((used)) static void start(long *sp)
{
	u32 first, count, block, page, i, bad = 0;
	long fd, n;

	if (sp[0] != 3)
		die("usage: p1onenand FIRST COUNT", 0);
	first = number((char *)sp[2]);
	count = number((char *)sp[3]);
	if (first + count > BLOCKS)
		die("beyond the last block", BLOCKS - 1);

	fd = sys(__NR_open, (long)"/dev/mem", O_RDWR | O_SYNC, 0, 0, 0, 0);
	if (fd < 0)
		die("open /dev/mem", fd);
	n = sys(__NR_mmap2, 0, 0x20000, PROT_READ | PROT_WRITE, MAP_SHARED,
		fd, BASE >> 12);
	if ((u32)n > 0xfffff000u)
		die("mmap", n);
	chip = (void *)n;

	say("chip", get(MANUFACTURER) << 16 | get(DEVICE));
	say("version, buffers", get(VERSION) << 16 | get(NUM_BUFFERS));
	say("config", get(SYS_CFG1));
	if (get(MANUFACTURER) != 0xec || get(DEVICE) != 0x50 ||
	    get(VERSION) != 0x013e)
		die("not the chip from the stock log", 0);
	if (get(SYS_CFG1) & 0x0100)
		die("its error correction is off", 0);

	for (block = first; block < first + count; block++) {
		u32 *o = out;
		char *p = (char *)out;
		u32 before = bad;

		for (page = 0; page < PAGES; page++) {
			bad += load(block, page);
			for (i = 0; i < MAIN; i += 4)
				*o++ = *(volatile u32 *)(chip + DATARAM + i);
			for (i = 0; i < SPARE; i += 4)
				*o++ = *(volatile u32 *)(chip + SPARERAM + i);
		}
		if (bad != before)
			say("unreadable pages, block<<16|pages",
			    block << 16 | (bad - before));
		while (p < (char *)o) {
			n = sys(__NR_write, 1, (long)p, (char *)o - p, 0, 0, 0);
			if (n <= 0)
				die("write", n);
			p += n;
		}
	}
	say("done, bad pages", bad);
	sys(__NR_exit, 0, 0, 0, 0, 0, 0);
}

__attribute__((naked, used)) void _start(void)
{
	asm("mov r0, sp\n\tbic sp, sp, #7\n\tbl start");
}

/*
 * p1kexec IMAGE: replace the running kernel with a p1-*.img (shim + zImage +
 * dtb), at the address the bootloader uses. shim.S then sets the screen up
 * again. No libc: the kernel.org toolchain has none.
 */
#include <asm/unistd.h>
#include <linux/reboot.h>
#include <linux/kexec.h>

#define LOAD	0x32000000
#define MAX	(16 << 20)

static char image[MAX];

static long sys(long n, long a, long b, long c, long d)
{
	register long r7 asm("r7") = n;
	register long r0 asm("r0") = a;
	register long r1 asm("r1") = b;
	register long r2 asm("r2") = c;
	register long r3 asm("r3") = d;

	asm volatile("svc 0" : "+r"(r0) : "r"(r7), "r"(r1), "r"(r2), "r"(r3)
		     : "memory", "cc");
	return r0;
}

/* Prints "p1kexec: WHAT -errno" and leaves */
static void die(const char *what, long err)
{
	char num[] = " -000\n";
	int len = 0;

	while (what[len])
		len++;
	err = -err;
	num[4] += err & 7;		/* octal, saves a division */
	num[3] += (err >> 3) & 7;
	num[2] += (err >> 6) & 7;
	sys(__NR_write, 2, (long)"p1kexec: ", 9, 0);
	sys(__NR_write, 2, (long)what, len, 0);
	sys(__NR_write, 2, (long)num, 6, 0);
	sys(__NR_exit, 1, 0, 0, 0);
}

__attribute__((used)) static void start(long *sp)
{
	struct kexec_segment seg;
	long fd, n, size = 0;

	if (sp[0] != 2)
		die("usage: p1kexec IMAGE", 0);
	fd = sys(__NR_open, sp[2], 0, 0, 0);
	if (fd < 0)
		die("open, errno in octal", fd);
	while ((n = sys(__NR_read, fd, (long)image + size, MAX - size, 0)) > 0)
		size += n;
	if (n < 0 || size < 8192 || size == MAX)
		die("read, errno in octal", n);
	if (*(unsigned int *)(image + 0x24) != 0x016f2818)
		die("not a zImage", 0);

	seg.buf = image;
	seg.bufsz = size;
	seg.mem = (void *)LOAD;
	seg.memsz = (size + 4095) & ~4095;
	n = sys(__NR_kexec_load, LOAD, 1, (long)&seg, KEXEC_ARCH_ARM);
	if (n < 0)
		die("kexec_load, errno in octal", n);
	n = sys(__NR_reboot, LINUX_REBOOT_MAGIC1, LINUX_REBOOT_MAGIC2,
		LINUX_REBOOT_CMD_KEXEC, 0);
	die("reboot, errno in octal", n);
}

__attribute__((naked, used)) void _start(void)
{
	asm("mov r0, sp\n\tbic sp, sp, #7\n\tbl start");
}

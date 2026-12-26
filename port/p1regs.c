/*
 * p1regs mem ADDR COUNT       print COUNT 32-bit registers from physical ADDR
 * p1regs i2c BUS CHIP REG COUNT [w]
 *                             print COUNT registers of an I2C chip (w: 16-bit)
 *
 * Numbers are hex. Only reads: no write is ever sent, apart from the register
 * number an I2C read starts with. Needs CONFIG_I2C_CHARDEV for i2c.
 */
#include <asm/unistd.h>
#include <linux/mman.h>
#include <asm/fcntl.h>
#include <linux/i2c.h>
#include <linux/i2c-dev.h>

typedef unsigned int u32;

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

static void hex(u32 v, int digits, char end)
{
	char s[9];
	int i;

	for (i = 0; i < digits; i++)
		s[i] = "0123456789abcdef"[(v >> (4 * (digits - 1 - i))) & 15];
	s[digits] = end;
	sys(__NR_write, 1, (long)s, digits + 1, 0, 0, 0);
}

static u32 num(const char *s)
{
	u32 v = 0;

	if (s[0] == '0' && s[1] == 'x')
		s += 2;
	for (; *s; s++)
		v = v * 16 + (*s <= '9' ? *s - '0' : (*s | 32) - 'a' + 10);
	return v;
}

static int fail(const char *s, u32 v)
{
	int n = 0;

	while (s[n])
		n++;
	sys(__NR_write, 2, (long)s, n, 0, 0, 0);
	hex(v, 8, '\n');
	return 1;
}

static int mem(u32 addr, u32 count)
{
	long fd = sys(__NR_open, (long)"/dev/mem", O_RDONLY | O_SYNC, 0, 0, 0, 0);
	volatile u32 *p;
	u32 i;

	if (fd < 0)
		return fail("/dev/mem ", -fd);
	p = (void *)sys(__NR_mmap2, 0, 0x1000, PROT_READ, MAP_SHARED, fd, addr >> 12);
	if ((u32)p > 0xfffff000)
		return fail("mmap ", -(u32)p);
	for (i = 0; i < count && (addr & 0xffc) + 4 * i < 0x1000; i++) {
		hex(addr + 4 * i, 8, ' ');
		hex(p[(addr & 0xffc) / 4 + i], 8, '\n');
	}
	return 0;
}

static int i2c(u32 bus, u32 chip, u32 reg, u32 count, int wide)
{
	char dev[] = "/dev/i2c-0";
	long fd, r;

	dev[9] += bus;
	fd = sys(__NR_open, (long)dev, O_RDWR, 0, 0, 0, 0);
	if (fd < 0)
		return fail("/dev/i2c ", -fd);
	for (; count--; reg++) {
		unsigned char a = reg, v[2] = { 0, 0 };
		struct i2c_msg m[2] = {
			{ .addr = chip, .flags = 0, .len = 1, .buf = &a },
			{ .addr = chip, .flags = I2C_M_RD, .len = wide ? 2 : 1, .buf = v },
		};
		struct i2c_rdwr_ioctl_data d = { m, 2 };

		r = sys(__NR_ioctl, fd, I2C_RDWR, (long)&d, 0, 0, 0);
		if (r < 0)
			return fail("i2c read ", -r);
		hex(reg, 2, ' ');
		hex(v[0] | v[1] << 8, wide ? 4 : 2, '\n');
	}
	return 0;
}

__attribute__((used)) int start(long *sp)
{
	long argc = sp[0];
	char **argv = (char **)(sp + 1);

	if (argc == 4 && argv[1][0] == 'm')
		return mem(num(argv[2]), num(argv[3]));
	if ((argc == 6 || argc == 7) && argv[1][0] == 'i')
		return i2c(num(argv[2]), num(argv[3]), num(argv[4]), num(argv[5]), argc == 7);
	return fail("usage: p1regs mem ADDR COUNT | i2c BUS CHIP REG COUNT [w] ", argc);
}

__attribute__((naked, noreturn)) void _start(void)
{
	asm("mov r0, sp\n bl start\n mov r7, #1\n svc 0\n");
}

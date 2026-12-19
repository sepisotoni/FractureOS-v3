/* Read-only S3C2412 wake-dispatch register snapshot for the observed ONE v6.
 * Running-state values do not establish the values at boot or during sleep. */
#include <fcntl.h>
#include <stdio.h>
#include <sys/mman.h>
#include <unistd.h>

static int read_number(const char *path)
{
    FILE *file = fopen(path, "r");
    int value = -1;
    if (!file) return -1;
    if (fscanf(file, "%d", &value) != 1) value = -1;
    fclose(file);
    return value;
}

int main(void)
{
    const volatile unsigned int *gpio, *clock;
    int fd;
    if (read_number("/proc/barcelona/modelid") != 19 ||
        read_number("/proc/barcelona/cputype") != 4) {
        fprintf(stderr, "This read-only diagnostic supports the investigated ONE v6 only.\n");
        return 1;
    }
    fd = open("/dev/mem", O_RDONLY | O_SYNC);
    if (fd < 0) { perror("open /dev/mem"); return 1; }
    gpio = mmap(NULL, 4096, PROT_READ, MAP_SHARED, fd, 0x56000000);
    clock = mmap(NULL, 4096, PROT_READ, MAP_SHARED, fd, 0x4c000000);
    close(fd);
    if (gpio == MAP_FAILED || clock == MAP_FAILED) {
        perror("map registers");
        if (gpio != MAP_FAILED) munmap((void *)gpio, 4096);
        if (clock != MAP_FAILED) munmap((void *)clock, 4096);
        return 1;
    }
    printf("gpfcon=0x%08x\ngpfdat=0x%08x\nextint0=0x%08x\n"
           "gpio_b0=0x%08x\ngstatus1_2412=0x%08x\npwrcfg=0x%08x\n"
           "inform0=0x%08x\ninform1=0x%08x\n",
           gpio[0x50/4], gpio[0x54/4], gpio[0x98/4], gpio[0xb0/4],
           gpio[0xc0/4], clock[0x24/4], clock[0x70/4], clock[0x74/4]);
    munmap((void *)gpio, 4096);
    munmap((void *)clock, 4096);
    return 0;
}

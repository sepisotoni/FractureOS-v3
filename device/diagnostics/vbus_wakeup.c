/* ONE v6 test helper for the existing kernel's USB wake setting. */
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>

#define USB_VBUS_WAKEUP _IOW('U', 23, unsigned int)

static int read_number(const char *path)
{
    FILE *file = fopen(path, "r");
    int value = -1;
    if (!file) return -1;
    if (fscanf(file, "%d", &value) != 1) value = -1;
    fclose(file);
    return value;
}

int main(int argc, char **argv)
{
    unsigned int enable;
    int fd, result;
    if (argc != 2 || (strcmp(argv[1], "on") && strcmp(argv[1], "off"))) {
        fprintf(stderr, "Usage: %s on|off\n", argv[0]);
        return 2;
    }
    if (read_number("/proc/barcelona/modelid") != 19 ||
        read_number("/proc/barcelona/cputype") != 4) {
        fprintf(stderr, "This test supports the investigated ONE v6 only.\n");
        return 1;
    }
    enable = !strcmp(argv[1], "on");
    fd = open("/dev/hwstatus", O_RDONLY);
    if (fd < 0) { perror("open hwstatus"); return 1; }
    result = ioctl(fd, USB_VBUS_WAKEUP, &enable);
    if (result < 0) perror("set USB wake flag");
    if (close(fd) < 0 && result == 0) { perror("close hwstatus"); return 1; }
    if (result < 0) return 1;
    printf("USB wake request %s accepted. Physical wake remains to be tested.\n", enable ? "on" : "off");
    return 0;
}

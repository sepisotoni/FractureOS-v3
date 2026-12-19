/* One-shot read-only transfer from the ONE v6 internal storage.
 * The host verifies the peer and one-use token before saving the bytes. */
#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <unistd.h>

#ifdef FRACTURE_STORAGE_TEST
#ifndef FRACTURE_STORAGE_BYTES
#error test builds must specify a storage size
#endif
#else
#define FRACTURE_STORAGE_BYTES 513802240UL
#endif

static int send_all(int fd, const void *data, size_t length)
{
    const unsigned char *p = data;
    while (length) {
        ssize_t n = send(fd, p, length, 0);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        p += n;
        length -= (size_t)n;
    }
    return 0;
}

int main(int argc, char **argv)
{
    struct sockaddr_in target;
    struct stat st;
    unsigned char buffer[32768];
    unsigned long count, port, remaining;
    char *end;
    const char *storage_path = "/dev/mmcblk0";
    int disk = -1, sock = -1, result = 1;
    if ((argc != 5 && argc != 6) || (argc == 6 && strcmp(argv[5], "--samples")) ||
        strlen(argv[3]) != 64 || strspn(argv[3], "0123456789abcdef") != 64) return 2;
    errno = 0; port = strtoul(argv[2], &end, 10);
    if (errno || *end || port == 0 || port > 65535) return 2;
    errno = 0; count = strtoul(argv[4], &end, 10);
    if (errno || *end || !count || count > FRACTURE_STORAGE_BYTES) return 2;
    if (argc == 6 && count != FRACTURE_STORAGE_BYTES) return 2;
    memset(&target, 0, sizeof target);
    target.sin_family = AF_INET;
    target.sin_port = htons((unsigned short)port);
    if (inet_pton(AF_INET, argv[1], &target.sin_addr) != 1) return 2;
    signal(SIGPIPE, SIG_IGN);
#ifdef FRACTURE_STORAGE_TEST
    storage_path = getenv("FRACTURE_SNAPSHOT_TEST_SOURCE");
    if (!storage_path) return 2;
#endif
    disk = open(storage_path, O_RDONLY);
    if (disk < 0 || fstat(disk, &st) ||
#ifdef FRACTURE_STORAGE_TEST
        !S_ISREG(st.st_mode)
#else
        !S_ISBLK(st.st_mode)
#endif
       ) { perror("open storage"); goto done; }
    sock = socket(AF_INET, SOCK_STREAM, 0);
    if (sock < 0 || connect(sock, (struct sockaddr *)&target, sizeof target)) { perror("connect"); goto done; }
    if (send_all(sock, argv[3], 64)) { perror("send token"); goto done; }
    remaining = count;
    while (remaining) {
        size_t want = remaining < sizeof buffer ? (size_t)remaining : sizeof buffer;
        ssize_t n = read(disk, buffer, want);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) { perror("read storage"); goto done; }
        if (send_all(sock, buffer, (size_t)n)) { perror("send storage"); goto done; }
        remaining -= (unsigned long)n;
    }
    if (argc == 6) {
        uint32_t state;
        char prefix[9];
        unsigned i;
        memcpy(prefix, argv[3], 8); prefix[8] = 0;
        state = (uint32_t)strtoul(prefix, NULL, 16);
        for (i = 0; i < 16; ++i) {
            unsigned long offset;
            size_t left = 65536;
            state = state * 1664525U + 1013904223U;
            offset = ((unsigned long)state % (FRACTURE_STORAGE_BYTES - 65536UL)) & ~511UL;
            if (lseek(disk, (off_t)offset, SEEK_SET) != (off_t)offset) { perror("seek sample"); goto done; }
            while (left) {
                size_t want = left < sizeof buffer ? left : sizeof buffer;
                ssize_t n = read(disk, buffer, want);
                if (n < 0 && errno == EINTR) continue;
                if (n <= 0) { perror("read sample"); goto done; }
                if (send_all(sock, buffer, (size_t)n)) { perror("send sample"); goto done; }
                left -= (size_t)n;
            }
        }
    }
    printf("Transferred %lu storage bytes\n", count);
    result = 0;
done:
    if (sock >= 0) close(sock);
    if (disk >= 0) close(disk);
    return result;
}

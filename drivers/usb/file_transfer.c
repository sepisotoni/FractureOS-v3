/* Experimental push transfer: stage, read back, then commit on host approval. */
#include "file_transfer.h"
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define FILE_HEADER 12
#define FILE_CHUNK 4096

static volatile sig_atomic_t transfer_stopping;
void fracture_file_request_stop(void) { transfer_stopping = 1; }

static int transfer_read(int fd, void *buffer, size_t count)
{
    unsigned char *p = buffer;
    while (count) {
        if (transfer_stopping) return -1;
        ssize_t n = read(fd, p, count);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        p += n; count -= (size_t)n;
    }
    return 0;
}

static int transfer_write(int fd, const void *buffer, size_t count)
{
    const unsigned char *p = buffer;
    while (count) {
        if (transfer_stopping) return -1;
        ssize_t n = write(fd, p, count);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        p += n; count -= (size_t)n;
    }
    return 0;
}

static int valid_size(unsigned kind, uint32_t size)
{
    switch (kind) {
    case 0: return size == 18432;
    case 1: return size == 4608;
    case 2: return size >= 32 && size <= 8192;
    case 3: return size == 153600;
    case 4: return size >= 38402 && size <= 86402 && (size - 2) % 9600 == 0;
    default: return 0;
    }
}

int fracture_file_receive(int fd, const char *const destinations[5])
{
    unsigned char header[FILE_HEADER], buffer[FILE_CHUNK], reply;
    uint32_t size, left;
    unsigned kind;
    char *temporary = NULL;
    int file = -1, result = -1;
    size_t path_length;
    if (fd < 0 || !destinations || transfer_read(fd, header, sizeof header)) return -1;
    kind = header[4];
    size = (uint32_t)header[8] | (uint32_t)header[9] << 8 |
           (uint32_t)header[10] << 16 | (uint32_t)header[11] << 24;
    if (memcmp(header, "FUP1", 4) || header[5] || header[6] || header[7] ||
        kind >= 5 || !destinations[kind] || !valid_size(kind, size)) goto done;
    path_length = strlen(destinations[kind]);
    if (!path_length || path_length > 1000) goto done;
    temporary = malloc(path_length + sizeof ".fracture-XXXXXX");
    if (!temporary) goto done;
    memcpy(temporary, destinations[kind], path_length);
    memcpy(temporary + path_length, ".fracture-XXXXXX", sizeof ".fracture-XXXXXX");
    file = mkstemp(temporary);
    if (file < 0) goto done;
    reply = 'R';
    if (transfer_write(fd, &reply, 1)) goto done;
    for (left = size; left;) {
        size_t chunk = left > sizeof buffer ? sizeof buffer : left;
        if (transfer_read(fd, buffer, chunk) || transfer_write(file, buffer, chunk)) goto done;
        left -= (uint32_t)chunk;
    }
    if (fsync(file) || lseek(file, 0, SEEK_SET) < 0) goto done;
    for (left = size; left;) {
        size_t chunk = left > sizeof buffer ? sizeof buffer : left;
        if (transfer_read(file, buffer, chunk) || transfer_write(fd, buffer, chunk)) goto done;
        left -= (uint32_t)chunk;
    }
    if (transfer_read(fd, &reply, 1) || reply != 'C' || transfer_stopping) goto done;
    if (close(file)) { file = -1; goto done; }
    file = -1;
    if (rename(temporary, destinations[kind])) goto done;
    result = 0;
    reply = 'K';
    if (transfer_write(fd, &reply, 1)) result = -1;
done:
    if (file >= 0) close(file);
    if (temporary) { unlink(temporary); free(temporary); }
    return result;
}

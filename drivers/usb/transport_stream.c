#include "transport_stream.h"
#include <errno.h>
#include <string.h>
#include <unistd.h>

void fracture_frame_reader_init(struct fracture_frame_reader *reader, int fd)
{
    memset(reader, 0, sizeof *reader);
    reader->fd = fd;
}

static int read_exact(struct fracture_frame_reader *r, uint8_t *out, size_t length)
{
    unsigned empty = 0;
    while (length) {
        size_t n;
        if (r->start == r->end) {
            /* GadgetFS completes a read on a short packet or a full buffer.
             * Read whole packets of a known payload directly, without waiting
             * for the next frame. The scratch packet retains any bytes past
             * a header or an incomplete final packet. */
            size_t whole = length - length % FRACTURE_USB_PACKET_SIZE;
            ssize_t got;
            do { got = whole ? read(r->fd, out, whole) :
                               read(r->fd, r->packet, sizeof r->packet); }
            while (got < 0 && errno == EINTR);
            if (got < 0) return -1;
            if (!got) {
                if (++empty == 16) { errno = EIO; return -1; }
                continue;
            }
            empty = 0;
            if (whole) {
                out += got;
                length -= (size_t)got;
                continue;
            }
            r->start = 0;
            r->end = (size_t)got;
        }
        n = r->end - r->start;
        if (n > length) n = length;
        memcpy(out, r->packet + r->start, n);
        r->start += n;
        out += n;
        length -= n;
    }
    return 0;
}

int fracture_frame_read(struct fracture_frame_reader *reader, struct fracture_frame_header *header,
                        uint8_t *payload, size_t capacity)
{
    uint8_t bytes[FRACTURE_FRAME_HEADER];
    if (!reader || !header) { errno = EINVAL; return -1; }
    if (read_exact(reader, bytes, sizeof bytes)) return -1;
    if (fracture_frame_decode(bytes, header)) { errno = EPROTO; return -1; }
    if (header->length > capacity || (header->length && !payload)) { errno = EMSGSIZE; return -1; }
    return read_exact(reader, payload, header->length);
}

static int write_packets(int fd, const uint8_t *data, size_t size)
{
    while (size) {
        size_t chunk = size > FRACTURE_USB_PACKET_SIZE ? FRACTURE_USB_PACKET_SIZE : size;
        ssize_t n;
        do { n = write(fd, data, chunk); } while (n < 0 && errno == EINTR);
        if (n < 0) return -1;
        if ((size_t)n != chunk) { errno = EIO; return -1; }
        data += chunk;
        size -= chunk;
    }
    return 0;
}

int fracture_frame_write(int fd, const struct fracture_frame_header *header, const uint8_t *payload)
{
    uint8_t bytes[FRACTURE_FRAME_HEADER];
    if (fracture_frame_encode(bytes, header) || (header->length && !payload)) { errno = EINVAL; return -1; }
    if (write_packets(fd, bytes, sizeof bytes)) return -1;
    return write_packets(fd, payload, header->length);
}

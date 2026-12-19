#ifndef FRACTURE_USB_TRANSPORT_STREAM_H
#define FRACTURE_USB_TRANSPORT_STREAM_H

#include "transport_frame.h"

#define FRACTURE_USB_PACKET_SIZE 64

struct fracture_frame_reader {
    int fd;
    uint8_t packet[FRACTURE_USB_PACKET_SIZE];
    size_t start, end;
};

void fracture_frame_reader_init(struct fracture_frame_reader *reader, int fd);
/* A negative return means the session must be closed. */
int fracture_frame_read(struct fracture_frame_reader *reader, struct fracture_frame_header *header,
                        uint8_t *payload, size_t capacity);
/* The caller must hold its output lock for the entire call. */
int fracture_frame_write(int fd, const struct fracture_frame_header *header, const uint8_t *payload);

#endif

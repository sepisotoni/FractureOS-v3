#ifndef FRACTURE_USB_TRANSPORT_FRAME_H
#define FRACTURE_USB_TRANSPORT_FRAME_H

#include <stddef.h>
#include <stdint.h>

#define FRACTURE_FRAME_HEADER 12
#define FRACTURE_FRAME_MAX_PAYLOAD 2048

enum fracture_frame_kind {
    FRACTURE_OPEN = 1, FRACTURE_OPEN_OK = 2, FRACTURE_DATA = 3,
    FRACTURE_CREDIT = 4, FRACTURE_CLOSE = 5, FRACTURE_ERROR = 6,
    FRACTURE_PING = 7, FRACTURE_PONG = 8,
    FRACTURE_RESET = 9, FRACTURE_RESET_OK = 10
};

struct fracture_frame_header {
    uint8_t kind;
    uint16_t stream;
    uint32_t length;
};

/* These functions only parse or create a header. Callers must reassemble the
 * byte stream without losing bytes when a USB packet crosses a frame boundary. */
int fracture_frame_decode(const uint8_t bytes[FRACTURE_FRAME_HEADER], struct fracture_frame_header *out);
int fracture_frame_encode(uint8_t bytes[FRACTURE_FRAME_HEADER], const struct fracture_frame_header *in);

#endif

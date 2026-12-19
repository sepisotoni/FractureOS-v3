#include "transport_frame.h"
#include <string.h>

static int valid(const struct fracture_frame_header *h)
{
    if (!h || h->length > FRACTURE_FRAME_MAX_PAYLOAD) return 0;
    if (h->kind == FRACTURE_PING || h->kind == FRACTURE_PONG ||
        h->kind == FRACTURE_RESET || h->kind == FRACTURE_RESET_OK)
        return h->stream == 0 && h->length == 4;
    if (!h->stream) return 0;
    switch (h->kind) {
    case FRACTURE_OPEN: return h->length == 2;
    case FRACTURE_OPEN_OK: case FRACTURE_CLOSE: return h->length == 0;
    case FRACTURE_DATA: return h->length > 0;
    case FRACTURE_CREDIT: return h->length == 4;
    case FRACTURE_ERROR: return h->length == 1;
    default: return 0;
    }
}

int fracture_frame_decode(const uint8_t bytes[FRACTURE_FRAME_HEADER], struct fracture_frame_header *out)
{
    struct fracture_frame_header h;
    if (!bytes || !out || memcmp(bytes, "FUSB", 4) || bytes[4] != 1) return -1;
    h.kind = bytes[5];
    h.stream = (uint16_t)((unsigned)bytes[6] | (unsigned)bytes[7] << 8);
    h.length = (uint32_t)bytes[8] | (uint32_t)bytes[9] << 8 |
               (uint32_t)bytes[10] << 16 | (uint32_t)bytes[11] << 24;
    if (!valid(&h)) return -1;
    *out = h;
    return 0;
}

int fracture_frame_encode(uint8_t bytes[FRACTURE_FRAME_HEADER], const struct fracture_frame_header *in)
{
    if (!bytes || !valid(in)) return -1;
    memcpy(bytes, "FUSB", 4);
    bytes[4] = 1;
    bytes[5] = in->kind;
    bytes[6] = (uint8_t)in->stream;
    bytes[7] = (uint8_t)(in->stream >> 8);
    bytes[8] = (uint8_t)in->length;
    bytes[9] = (uint8_t)(in->length >> 8);
    bytes[10] = (uint8_t)(in->length >> 16);
    bytes[11] = (uint8_t)(in->length >> 24);
    return 0;
}

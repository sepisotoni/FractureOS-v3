#include "echo_descriptors.h"
#include <string.h>

static void le16(uint8_t *dst, unsigned n)
{
    dst[0] = (uint8_t)n;
    dst[1] = (uint8_t)(n >> 8);
}

static void le32(uint8_t *dst, unsigned n)
{
    le16(dst, n);
    le16(dst + 2, n >> 16);
}

static size_t unicode(uint8_t *dst, const char *text)
{
    size_t pos = 0;
    do {
        dst[pos++] = (uint8_t)*text;
        dst[pos++] = 0;
    } while (*text++);
    return pos;
}

void fracture_usb_descriptors(uint8_t out[54], uint16_t vendor, uint16_t product)
{
    /* gadgetfs native tag, full-speed configuration, device descriptor */
    static const uint8_t descriptor[54] = {
        0,0,0,0,
        9,2,32,0,1,1,0,0x80,50,
        9,4,0,0,2,0xff,0,0,0,
        7,5,0x01,2,64,0,0,
        7,5,0x82,2,64,0,0,
        18,1,0,2,0,0,0,8,0,0,0,0,0,1,1,2,0,1
    };
    memcpy(out, descriptor, sizeof descriptor);
    le16(out + 44, vendor);
    le16(out + 46, product);
}

int fracture_usb_control(const struct fracture_usb_request *r, uint8_t *out, size_t capacity)
{
    uint8_t data[FRACTURE_USB_MAX_CONTROL];
    size_t length = 0, n;
    if (!r || !out)
        return -1;
    memset(data, 0, sizeof data);
    if (r->type == 0x80 && r->request == 6 && r->index == 0 && r->value == 0x03ee) {
        data[0] = 18;
        data[1] = 3;
        /* The OS signature excludes a UTF-16 terminator. */
        memcpy(data + 2, "M\0S\0F\0T\x00" "1\x00" "0\x00" "0\x00", 14);
        data[16] = FRACTURE_USB_VENDOR_REQUEST;
        length = 18;
    } else if (r->type == 0xc0 && r->request == FRACTURE_USB_VENDOR_REQUEST &&
               r->value == 0 && r->index == 4) {
        le32(data, 40);
        le16(data + 4, 0x100);
        le16(data + 6, 4);
        data[8] = 1;
        data[17] = 1;
        memcpy(data + 18, "WINUSB", 6);
        length = 40;
    } else if ((r->type == 0xc0 || r->type == 0xc1) && r->request == FRACTURE_USB_VENDOR_REQUEST &&
               r->value == 0 && r->index == 5) {
        le32(data, 142);
        le16(data + 4, 0x100);
        le16(data + 6, 5);
        le16(data + 8, 1);
        le32(data + 10, 132);
        le32(data + 14, 1);
        le16(data + 18, 40);
        n = unicode(data + 20, "DeviceInterfaceGUID");
        if (n != 40) return -1;
        le32(data + 60, 78);
        n = unicode(data + 64, "{F232E7CD-4322-47C6-B184-1E57B41C6D09}");
        if (n != 78) return -1;
        length = 142;
    } else if (r->type == 0x80 && r->request == 6 && (r->value >> 8) == 3) {
        unsigned id = r->value & 0xff;
        if (id == 0 && r->index == 0) {
            data[0] = 4; data[1] = 3; data[2] = 9; data[3] = 4;
            length = 4;
        } else if ((id == 1 || id == 2) && (r->index == 0x0409 || r->index == 0)) {
            data[1] = 3;
            n = unicode(data + 2, id == 1 ? "FractureOS" : "FractureOS USB test");
            length = n; /* exclude the terminating UTF-16 zero, include header */
            data[0] = (uint8_t)length;
        } else {
            return -1;
        }
    } else {
        return -1;
    }
    if (length > r->length) length = r->length;
    if (length > capacity) return -1;
    memcpy(out, data, length);
    return (int)length;
}

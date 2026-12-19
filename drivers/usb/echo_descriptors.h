#ifndef FRACTURE_USB_ECHO_DESCRIPTORS_H
#define FRACTURE_USB_ECHO_DESCRIPTORS_H

#include <stddef.h>
#include <stdint.h>

/* Experimental, no production USB identity is assigned here. */
#define FRACTURE_USB_VENDOR_REQUEST 0x91
#define FRACTURE_USB_MAX_CONTROL 142

struct fracture_usb_request {
    uint8_t type;
    uint8_t request;
    uint16_t value;
    uint16_t index;
    uint16_t length;
};

/* Returns bytes written or -1 when this handler does not support a request. */
int fracture_usb_control(const struct fracture_usb_request *request, uint8_t *out, size_t capacity);
void fracture_usb_descriptors(uint8_t out[54], uint16_t vendor, uint16_t product);

#endif

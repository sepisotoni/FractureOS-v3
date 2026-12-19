#ifndef FRACTURE_USB_TRANSPORT_MUX_H
#define FRACTURE_USB_TRANSPORT_MUX_H

#include <stddef.h>
#include <stdint.h>

/* Experimental only. The caller supplies a local address and an explicit
 * port allowlist; USB peers cannot choose an arbitrary network destination. */
int fracture_mux_run(int input_fd, int output_fd, const char *local_address,
                     const uint16_t *ports, size_t port_count);

#endif

#ifndef FRACTURE_USB_TRANSPORT_MUX_H
#define FRACTURE_USB_TRANSPORT_MUX_H

#include <stddef.h>
#include <stdint.h>

/* Experimental only. The caller supplies a local address and an explicit
 * port allowlist; USB peers cannot choose an arbitrary network destination. */
int fracture_mux_run(int input_fd, int output_fd, const char *local_address,
                     const uint16_t *ports, size_t port_count);

/* Optional process watchdog. Called from the main or worker thread with 1
 * before a frame write, reset or teardown, and 0 when all such work ends.
 * A failed write keeps it armed until teardown. Idle reads are unguarded. */
int fracture_mux_run_guarded(int input_fd, int output_fd, const char *local_address,
                             const uint16_t *ports, size_t port_count,
                             void (*guard)(int));

#endif

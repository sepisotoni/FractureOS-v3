#ifndef FRACTURE_USB_FILE_SERVER_H
#define FRACTURE_USB_FILE_SERVER_H
#include <stdint.h>

/* Experimental local-only service. The caller owns the returned listener. */
int fracture_file_listen(uint16_t port);
int fracture_file_serve(int listener, const char *const paths[5]);
#endif

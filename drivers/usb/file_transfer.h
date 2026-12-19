#ifndef FRACTURE_USB_FILE_TRANSFER_H
#define FRACTURE_USB_FILE_TRANSFER_H

/* One bounded transfer over a connected byte stream. Paths are supplied by
 * trusted local code, never by the peer. Caller owns fd and must bound I/O. */
int fracture_file_receive(int fd, const char *const destinations[5]);

/* Async-signal-safe request for a blocked receiver to abort on EINTR. */
void fracture_file_request_stop(void);

#endif

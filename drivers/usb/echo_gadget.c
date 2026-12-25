/* Experimental GadgetFS full-speed echo, for an isolated test boot only.
 * It does not implement FractureOS transport or manage kernel modules.
 */
#include "echo_descriptors.h"
#ifdef FRACTURE_USB_MUX
#include "transport_mux.h"
#include <arpa/inet.h>
#endif
#ifdef FRACTURE_USB_FILES
#include "file_server.h"
#endif
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

enum { EVENT_CONNECT = 1, EVENT_DISCONNECT = 2, EVENT_SETUP = 3, EVENT_SUSPEND = 4 };
struct event {
    unsigned int type;
    union { unsigned char setup[8]; int speed; } value;
};
typedef char require_gadgetfs_event_size[(sizeof(struct event) == 12) ? 1 : -1];

static volatile sig_atomic_t stopping;
static void stop_handler(int signal_number) { (void)signal_number; stopping = 1; }
static void wake_handler(int signal_number)
{
    /* Rearm even if the alarm fires just before read starts. */
    if (signal_number == SIGALRM) alarm(1);
}
#ifdef FRACTURE_USB_MUX
/* This hook runs only in the dedicated mux subprocess. Never arm it while
 * waiting for an idle host; a timeout terminates the whole child so the ep0
 * parent can release the endpoints and the launcher can restore USB. */
static void mux_guard(int armed) { alarm(armed ? 5 : 0); }
#endif
static unsigned get16(const unsigned char *p) { return (unsigned)p[0] | (unsigned)p[1] << 8; }

/* Optional, read-only test hook for the investigated device's bus-power
 * status. Distinguish missing/unreadable data from a confirmed power loss. */
static int vbus_status(const char *path)
{
    char value[3];
    ssize_t n;
    int fd;
    if (!path || !*path) return -1;
    fd = open(path, O_RDONLY);
    if (fd < 0) return -1;
    do { n = read(fd, value, sizeof value); } while (n < 0 && errno == EINTR);
    close(fd);
    if (n < 1 || n > 2 || (value[0] != '0' && value[0] != '1') ||
        (n > 1 && value[1] != '\n')) return -1;
    return value[0] - '0';
}

static int vbus_disconnected(int power, int worker_running, int *seen)
{
    if (power == 1) *seen = 1;
    return worker_running && *seen && power == 0;
}

/* A failed data worker must not leave the control endpoint and modules held
 * forever. WNOHANG also keeps the control loop responsive while it runs. */
static int worker_exited(pid_t *child)
{
    pid_t result;
    if (*child <= 0) return 0;
    do { result = waitpid(*child, NULL, WNOHANG); } while (result < 0 && errno == EINTR);
    if (result == 0) return 0;
    if (result == *child || (result < 0 && errno == ECHILD)) { *child = -1; return 1; }
    return -1;
}

static int exact_write(int fd, const void *data, size_t size)
{
    ssize_t n;
    do { n = write(fd, data, size); } while (n < 0 && errno == EINTR && !stopping);
    if (n < 0) return -1;
    if ((size_t)n != size) { errno = EIO; return -1; }
    return 0;
}

static int endpoint(const char *root, const char *name, unsigned char address)
{
    char path[512];
    unsigned char config[] = {1,0,0,0, 7,5,0,2,64,0,0};
    int fd;
    ssize_t written;
    if (snprintf(path, sizeof path, "%s/%s", root, name) >= (int)sizeof path) {
        errno = ENAMETOOLONG; return -1;
    }
    fd = open(path, O_RDWR);
    if (fd < 0) return -1;
    config[6] = address;
    /* This kernel's ep_config returns zero after a successful enable. */
    do { written = write(fd, config, sizeof config); }
    while (written < 0 && errno == EINTR && !stopping);
    if (written != 0) {
        if (written > 0) errno = EIO;
        close(fd);
        return -1;
    }
    return fd;
}

static int serve_request(int fd, const unsigned char setup[8])
{
    struct fracture_usb_request request;
    unsigned char reply[FRACTURE_USB_MAX_CONTROL], dummy = 0;
    int n;
    request.type = setup[0];
    request.request = setup[1];
    request.value = (uint16_t)get16(setup + 2);
    request.index = (uint16_t)get16(setup + 4);
    request.length = (uint16_t)get16(setup + 6);
    /* GadgetFS delegates SET_CONFIGURATION to userspace for the status ACK. */
    if (request.type == 0 && request.request == 9 && request.index == 0 &&
        request.length == 0 && request.value <= 1)
        return read(fd, &dummy, 0) < 0 ? -1 : 0;
    n = fracture_usb_control(&request, reply, sizeof reply);
    if (n >= 0)
        return exact_write(fd, reply, (size_t)n);
    /* GadgetFS requests a stall by issuing I/O in the opposite direction. */
    if (request.type & 0x80)
        (void)read(fd, &dummy, 0);
    else
        (void)write(fd, &dummy, 0);
    return 0;
}

static void echo_worker(int in_fd, int out_fd)
{
    unsigned char buffer[64];
    signal(SIGTERM, SIG_DFL);
    for (;;) {
        ssize_t n = read(out_fd, buffer, sizeof buffer);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) _exit(n == 0 ? 0 : 1);
        if (exact_write(in_fd, buffer, (size_t)n)) _exit(1);
    }
}

int main(int argc, char **argv)
{
    char *end;
    unsigned long vendor, product;
    unsigned char descriptors[54];
    char ep0path[512];
    int ep0 = -1, out_fd = -1, in_fd = -1, result = 1;
    pid_t child = -1;
    struct sigaction action;
    const char *vbus_path = getenv("FRACTURE_USB_VBUS_PATH");
    int vbus_seen = 0;
#ifdef FRACTURE_USB_MUX
    int mux_mode = 0, i, first = 4;
    uint16_t mux_ports[16];
    size_t mux_port_count = 0;
    const char *mux_address = NULL;
    struct in_addr parsed_address;
#ifdef FRACTURE_USB_FILES
    pid_t file_child = -1;
    int file_listener = -1;
    uint16_t file_port = 0;
    if (argc >= 6 && !strcmp(argv[4], "--files")) {
        unsigned long port;
        errno = 0; port = strtoul(argv[5], &end, 10);
        if (errno || !argv[5][0] || *end || !port || port > 65535) return 2;
        file_port = (uint16_t)port;
        first = 6;
    }
#endif
    if (argc >= first + 3 && !strcmp(argv[first], "--mux")) {
        mux_mode = 1;
        mux_address = argv[first+1];
        if (inet_pton(AF_INET, mux_address, &parsed_address) != 1) return 2;
        for (i = first+2; i < argc; ++i) {
            unsigned long port;
            if (mux_port_count == sizeof mux_ports / sizeof mux_ports[0]) return 2;
            errno = 0; port = strtoul(argv[i], &end, 10);
            if (errno || !argv[i][0] || *end || !port || port > 65535) return 2;
            mux_ports[mux_port_count++] = (uint16_t)port;
        }
    } else if (argc != 4) {
        fprintf(stderr, "Usage: %s GADGETFS_DIRECTORY VENDOR_ID PRODUCT_ID [--mux LOCAL_ADDRESS PORT ...]\n", argv[0]);
        return 2;
    }
#ifdef FRACTURE_USB_FILES
    if (file_port) {
        int allowed = 0;
        if (!mux_mode || strcmp(mux_address, "127.0.0.1")) return 2;
        for (i = 0; i < (int)mux_port_count; ++i) if (mux_ports[i] == file_port) allowed = 1;
        if (!allowed) return 2;
    }
#endif
#else
    if (argc != 4) {
        fprintf(stderr, "Usage: %s GADGETFS_DIRECTORY VENDOR_ID PRODUCT_ID\n", argv[0]);
        return 2;
    }
#endif
    errno = 0; vendor = strtoul(argv[2], &end, 0);
    if (errno || !argv[2][0] || *end || !vendor || vendor > 65535) return 2;
    errno = 0; product = strtoul(argv[3], &end, 0);
    if (errno || !argv[3][0] || *end || !product || product > 65535) return 2;
    if (snprintf(ep0path, sizeof ep0path, "%s/s3c24xx_udc", argv[1]) >= (int)sizeof ep0path) return 2;
    memset(&action, 0, sizeof action);
    action.sa_handler = stop_handler;
    sigemptyset(&action.sa_mask);
    sigaction(SIGINT, &action, NULL);
    sigaction(SIGTERM, &action, NULL);
    action.sa_handler = wake_handler;
    sigaction(SIGCHLD, &action, NULL);
    sigaction(SIGALRM, &action, NULL);
#ifdef FRACTURE_USB_FILES
    if (file_port) {
        file_listener = fracture_file_listen(file_port);
        if (file_listener < 0) { perror("listen for file transfers"); goto cleanup; }
        file_child = fork();
        if (file_child < 0) { perror("fork file service"); goto cleanup; }
        if (file_child == 0) {
#ifdef FRACTURE_USB_FILE_TEST_PATH
            /* Only explicitly built private test binaries use this path. */
            static const char *const paths[5] = {
                FRACTURE_USB_FILE_TEST_PATH, FRACTURE_USB_FILE_TEST_PATH,
                FRACTURE_USB_FILE_TEST_PATH, FRACTURE_USB_FILE_TEST_PATH,
                FRACTURE_USB_FILE_TEST_PATH
            };
#else
            static const char *const paths[5] = {
                "/tmp/fracture-media.rgb", "/tmp/fracture-notice.rgb",
                "/mnt/sdcard/fracture-v3/weather.dat", "/mnt/sdcard/fracture-v3/wallpaper.rgb",
                "/tmp/fracture-wallpaper-gallery.rgb"
            };
#endif
            int status;
            signal(SIGTERM, SIG_DFL);
            signal(SIGINT, SIG_DFL);
            status = fracture_file_serve(file_listener, paths);
            close(file_listener);
            _exit(status ? 1 : 0);
        }
        close(file_listener); file_listener = -1;
    }
#endif
    ep0 = open(ep0path, O_RDWR);
    if (ep0 < 0) { perror("open ep0"); goto cleanup; }
    fracture_usb_descriptors(descriptors, (uint16_t)vendor, (uint16_t)product);
    if (exact_write(ep0, descriptors, sizeof descriptors)) { perror("configure ep0"); goto cleanup; }
    while (!stopping) {
        struct event events[4];
        ssize_t n;
        size_t i, count;
        int power = vbus_status(vbus_path);
        int exited = worker_exited(&child);
        if (vbus_disconnected(power, child > 0, &vbus_seen)) {
            fprintf(stderr, "USB bus power lost; restarting gadget\n");
            goto cleanup;
        }
        if (exited) { if (exited < 0) perror("wait for USB worker"); goto cleanup; }
#ifdef FRACTURE_USB_FILES
        exited = worker_exited(&file_child);
        if (exited) { if (exited < 0) perror("wait for file service"); goto cleanup; }
#endif
        /* GadgetFS in this kernel has no ep0 poll implementation. A periodic
         * interrupt closes the race where SIGCHLD arrives just before read. */
        if (child > 0
#ifdef FRACTURE_USB_FILES
            || file_child > 0
#endif
        ) alarm(1);
        n = read(ep0, events, sizeof events);
        alarm(0);
        if (n < 0 && (errno == EINTR || errno == EIDRM)) continue;
        if (n <= 0 || n % (ssize_t)sizeof events[0]) { perror("read gadget events"); goto cleanup; }
        count = (size_t)n / sizeof events[0];
        for (i = 0; i < count; ++i) {
            if (events[i].type == EVENT_DISCONNECT) { result = 0; goto cleanup; }
            if (events[i].type == EVENT_CONNECT && child < 0) {
                fprintf(stderr, "USB connected at speed %d\n", events[i].value.speed);
                /* The archived GadgetFS has a broken deferred endpoint path.
                 * Configure once the controller reports a known speed. */
                out_fd = endpoint(argv[1], "ep1out-bulk", 0x01);
                in_fd = endpoint(argv[1], "ep2in-bulk", 0x82);
                if (out_fd < 0 || in_fd < 0) { perror("configure bulk endpoints"); goto cleanup; }
                child = fork();
                if (child < 0) { perror("fork"); goto cleanup; }
                if (child == 0) {
                    close(ep0);
#ifdef FRACTURE_USB_MUX
                    if (mux_mode) {
                        signal(SIGTERM, SIG_DFL);
                        signal(SIGALRM, SIG_DFL);
                        (void)fracture_mux_run_guarded(out_fd, in_fd, mux_address, mux_ports, mux_port_count, mux_guard);
                        _exit(1);
                    }
#endif
                    echo_worker(in_fd, out_fd);
                }
            }
            if (events[i].type == EVENT_SETUP) {
                fprintf(stderr, "USB setup type=%02x request=%02x value=%04x index=%04x length=%u\n",
                        events[i].value.setup[0], events[i].value.setup[1],
                        get16(events[i].value.setup + 2), get16(events[i].value.setup + 4),
                        get16(events[i].value.setup + 6));
                if (serve_request(ep0, events[i].value.setup) && errno != EIDRM) {
                    perror("control request"); goto cleanup;
                }
            }
        }
    }
    result = 0;
cleanup:
    alarm(0);
    if (child > 0) { kill(child, SIGTERM); while (waitpid(child, NULL, 0) < 0 && errno == EINTR) {} }
#ifdef FRACTURE_USB_FILES
    if (file_child > 0) { kill(file_child, SIGTERM); while (waitpid(file_child, NULL, 0) < 0 && errno == EINTR) {} }
    if (file_listener >= 0) close(file_listener);
#endif
    if (out_fd >= 0) close(out_fd);
    if (in_fd >= 0) close(in_fd);
    if (ep0 >= 0) close(ep0);
    return result;
}

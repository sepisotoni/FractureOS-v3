#include "file_server.h"
#include "file_transfer.h"
#include <arpa/inet.h>
#include <errno.h>
#include <signal.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/types.h>
#include <unistd.h>

static volatile sig_atomic_t stopping;
static volatile sig_atomic_t active_client = -1;
static volatile sig_atomic_t active_listener = -1;

static void stop_server(int signal_number)
{
    (void)signal_number;
    stopping = 1;
    fracture_file_request_stop();
    /* close is signal-safe and also handles a signal arriving just before a
     * blocking accept/read. The service process exits after cleanup. */
    if (active_client >= 0) { close((int)active_client); active_client = -1; }
    if (active_listener >= 0) { close((int)active_listener); active_listener = -1; }
}

int fracture_file_listen(uint16_t port)
{
    struct sockaddr_in address;
    int listener;
    if (!port) { errno = EINVAL; return -1; }
    listener = socket(AF_INET, SOCK_STREAM, 0);
    if (listener < 0) return -1;
    memset(&address, 0, sizeof address);
    address.sin_family = AF_INET;
    address.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    address.sin_port = htons(port);
    if (bind(listener, (struct sockaddr *)&address, sizeof address) || listen(listener, 1)) {
        int saved = errno;
        close(listener);
        errno = saved;
        return -1;
    }
    return listener;
}

int fracture_file_serve(int listener, const char *const paths[5])
{
    struct sigaction action;
    if (!paths) { errno = EINVAL; return -1; }
    active_listener = listener;
    memset(&action, 0, sizeof action);
    action.sa_handler = stop_server;
    sigemptyset(&action.sa_mask);
    if (sigaction(SIGTERM, &action, NULL) || sigaction(SIGINT, &action, NULL)) return -1;
    signal(SIGPIPE, SIG_IGN);
    while (!stopping) {
        struct timeval timeout;
        int client = accept(listener, NULL, NULL);
        if (client < 0) {
            if (errno == EINTR && !stopping) continue;
            break;
        }
        active_client = client;
        if (stopping) { close(client); active_client = -1; break; }
        timeout.tv_sec = 120; timeout.tv_usec = 0;
        if (!setsockopt(client, SOL_SOCKET, SO_RCVTIMEO, &timeout, sizeof timeout) &&
            !setsockopt(client, SOL_SOCKET, SO_SNDTIMEO, &timeout, sizeof timeout))
            (void)fracture_file_receive(client, paths);
        if (active_client >= 0) { active_client = -1; close(client); }
    }
    active_listener = -1;
    return stopping ? 0 : -1;
}

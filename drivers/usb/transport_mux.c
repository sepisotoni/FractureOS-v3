#include "transport_mux.h"
#include "transport_stream.h"
#include <arpa/inet.h>
#include <netinet/tcp.h>
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <signal.h>
#include <stdlib.h>
#include <string.h>
#include <sys/select.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>
#ifdef FRACTURE_USB_DEBUG
#include <stdio.h>
#endif

#define MUX_STREAMS 8
#define MUX_WINDOW 8192

struct mux;
struct mux_stream {
    struct mux *mux;
    int used, stopped, sock, wake_read, wake_write;
    uint16_t id, port;
    uint32_t send_credit, receive_credit;
    unsigned char queue[MUX_WINDOW];
    size_t head, length;
};

struct mux {
    int input_fd, output_fd, failed;
    uint16_t last_id;
    struct in_addr address;
    const uint16_t *ports;
    size_t port_count;
    pthread_mutex_t lock, output_lock;
    pthread_cond_t stopped;
    unsigned active;
    void (*guard)(int);
    unsigned guarded;
    struct mux_stream streams[MUX_STREAMS];
};

static int nonblock(int fd)
{
    int flags = fcntl(fd, F_GETFL, 0);
    return flags < 0 ? -1 : fcntl(fd, F_SETFL, flags | O_NONBLOCK);
}

/* Called under mux->lock; a full pipe already represents a pending wake. */
static void wake_stream(struct mux_stream *s)
{
    unsigned char byte = 1;
    if (s->wake_write >= 0) {
        ssize_t n;
        do { n = write(s->wake_write, &byte, 1); } while (n < 0 && errno == EINTR);
    }
}

/* One process alarm covers overlapping writes, reset and teardown. Never
 * cancel another thread's deadline or extend it when a second guard starts.
 * Call with m->lock held. */
static void guard_begin(struct mux *m)
{
    if (m->guard && ++m->guarded == 1) m->guard(1);
}

static void guard_end(struct mux *m)
{
    if (m->guard && --m->guarded == 0) m->guard(0);
}

static void fail_session(struct mux *m)
{
    int i;
    pthread_mutex_lock(&m->lock);
    m->failed = 1;
    for (i = 0; i < MUX_STREAMS; ++i) {
        if (m->streams[i].used) {
            m->streams[i].stopped = 1;
            wake_stream(&m->streams[i]);
        }
    }
    pthread_mutex_unlock(&m->lock);
}

static int send_frame(struct mux *m, uint8_t kind, uint16_t id, const uint8_t *payload, uint32_t length)
{
    struct fracture_frame_header h;
    int result;
    h.kind = kind; h.stream = id; h.length = length;
    pthread_mutex_lock(&m->output_lock);
    pthread_mutex_lock(&m->lock);
    if (m->failed) {
        pthread_mutex_unlock(&m->lock);
        pthread_mutex_unlock(&m->output_lock);
        return -1;
    }
    guard_begin(m);
    pthread_mutex_unlock(&m->lock);
    result = fracture_frame_write(m->output_fd, &h, payload);
    /* A partial frame poisons the wire. Keep the watchdog armed on failure
     * in case the input thread is stuck waiting for the disconnected host. */
    if (result) fail_session(m);
    else {
        pthread_mutex_lock(&m->lock);
        guard_end(m);
        pthread_mutex_unlock(&m->lock);
    }
    pthread_mutex_unlock(&m->output_lock);
    return result;
}

static int send_error(struct mux *m, uint16_t id, uint8_t code)
{
    return send_frame(m, FRACTURE_ERROR, id, &code, 1);
}

static int allowed_port(const struct mux *m, uint16_t port)
{
    size_t i;
    for (i = 0; i < m->port_count; ++i)
        if (m->ports[i] == port) return 1;
    return 0;
}

static int connect_local(struct mux *m, uint16_t port)
{
    struct sockaddr_in addr;
    struct timeval timeout;
    fd_set write_set;
    int fd, result, error = 0;
    socklen_t size = sizeof error;
    fd = socket(AF_INET, SOCK_STREAM, 0);
    if (fd < 0 || fd >= FD_SETSIZE || nonblock(fd)) goto fail;
    memset(&addr, 0, sizeof addr);
    addr.sin_family = AF_INET; addr.sin_addr = m->address; addr.sin_port = htons(port);
    result = connect(fd, (struct sockaddr *)&addr, sizeof addr);
    if (result == 0) return fd;
    if (errno != EINPROGRESS) goto fail;
    FD_ZERO(&write_set); FD_SET(fd, &write_set);
    timeout.tv_sec = 2; timeout.tv_usec = 0;
    do { result = select(fd+1, NULL, &write_set, NULL, &timeout); } while (result < 0 && errno == EINTR);
    if (result <= 0 || getsockopt(fd, SOL_SOCKET, SO_ERROR, &error, &size) || error) goto fail;
    return fd;
fail:
    if (fd >= 0) close(fd);
    return -1;
}

static void *stream_worker(void *argument)
{
    struct mux_stream *s = argument;
    struct mux *m = s->mux;
    int report_close = 0, report_error = 0;
    uint8_t buffer[FRACTURE_FRAME_MAX_PAYLOAD];
    for (;;) {
        fd_set read_set, write_set;
        int sock, wake, reading, writing, result, stopped;
        pthread_mutex_lock(&m->lock);
        stopped = s->stopped || m->failed;
        sock = s->sock; wake = s->wake_read;
        reading = s->send_credit > 0; writing = s->length > 0;
        pthread_mutex_unlock(&m->lock);
        if (stopped) break;
        FD_ZERO(&read_set); FD_ZERO(&write_set);
        FD_SET(wake, &read_set);
        if (reading) FD_SET(sock, &read_set);
        if (writing) FD_SET(sock, &write_set);
        result = select((sock > wake ? sock : wake)+1, &read_set, &write_set, NULL, NULL);
        if (result < 0) {
            if (errno == EINTR) continue;
            report_error = 1; break;
        }
        if (FD_ISSET(wake, &read_set)) {
            while (read(wake, buffer, sizeof buffer) > 0) { }
        }
        if (reading && FD_ISSET(sock, &read_set)) {
            size_t limit;
            ssize_t n;
            pthread_mutex_lock(&m->lock);
            limit = s->send_credit;
            if (limit > sizeof buffer) limit = sizeof buffer;
            stopped = s->stopped || m->failed;
            pthread_mutex_unlock(&m->lock);
            if (stopped) break;
            if (!limit) continue;
            n = recv(sock, buffer, limit, 0);
            if (n == 0) { report_close = 1; break; }
            if (n < 0) {
                if (errno == EINTR || errno == EAGAIN || errno == EWOULDBLOCK) continue;
                report_error = 1; break;
            }
            pthread_mutex_lock(&m->lock);
            s->send_credit -= (uint32_t)n;
            pthread_mutex_unlock(&m->lock);
            if (send_frame(m, FRACTURE_DATA, s->id, buffer, (uint32_t)n)) break;
        }
        if (writing && FD_ISSET(sock, &write_set)) {
            size_t amount, first;
            ssize_t n;
            uint8_t credit[4];
            pthread_mutex_lock(&m->lock);
            amount = s->length;
            if (amount > sizeof buffer) amount = sizeof buffer;
            first = MUX_WINDOW - s->head;
            if (first > amount) first = amount;
            memcpy(buffer, s->queue+s->head, first);
            memcpy(buffer+first, s->queue, amount-first);
            stopped = s->stopped || m->failed;
            pthread_mutex_unlock(&m->lock);
            if (stopped) break;
            if (!amount) continue;
            n = send(sock, buffer, amount, MSG_NOSIGNAL);
            if (n < 0) {
                if (errno == EINTR || errno == EAGAIN || errno == EWOULDBLOCK) continue;
                report_error = 1; break;
            }
            if (!n) { report_error = 1; break; }
            pthread_mutex_lock(&m->lock);
            s->head = (s->head+(size_t)n) % MUX_WINDOW;
            s->length -= (size_t)n;
            s->receive_credit += (uint32_t)n;
            pthread_mutex_unlock(&m->lock);
            credit[0]=(uint8_t)n; credit[1]=(uint8_t)((unsigned)n>>8);
            credit[2]=(uint8_t)((unsigned)n>>16); credit[3]=(uint8_t)((unsigned)n>>24);
            if (send_frame(m, FRACTURE_CREDIT, s->id, credit, 4)) break;
        }
    }
#ifdef FRACTURE_USB_DEBUG
    if (report_close) fprintf(stderr, "USB mux: local service closed stream=%u port=%u\n", s->id, s->port);
    else if (report_error) fprintf(stderr, "USB mux: local service error stream=%u port=%u errno=%d\n", s->id, s->port, errno);
#endif
    if (report_close) (void)send_frame(m, FRACTURE_CLOSE, s->id, NULL, 0);
    else if (report_error) (void)send_error(m, s->id, 3);
    pthread_mutex_lock(&m->lock);
    close(s->sock); close(s->wake_read); close(s->wake_write);
    s->used = 0;
    m->active--;
    pthread_cond_broadcast(&m->stopped);
    pthread_mutex_unlock(&m->lock);
    return NULL;
}

static int open_stream(struct mux *m, uint16_t id, uint16_t port)
{
    struct mux_stream *s = NULL;
    pthread_attr_t attr;
    pthread_t thread;
    int fd, pipefd[2], i, result;
    if (!(id & 1) || id <= m->last_id) return -1;
    m->last_id = id;
    if (!allowed_port(m, port)) return send_error(m, id, 1);
    pthread_mutex_lock(&m->lock);
    for (i = 0; i < MUX_STREAMS; ++i)
        if (!m->streams[i].used) { s = &m->streams[i]; break; }
    if (s) {
        s->used = 1;
        s->stopped = 0;
        s->wake_read = -1;
        s->wake_write = -1;
        s->id = id;
    }
    pthread_mutex_unlock(&m->lock);
    if (!s) return send_error(m, id, 2);
    fd = connect_local(m, port);
    if (fd < 0) goto open_failed;
    if (pipe(pipefd)) { close(fd); goto open_failed; }
    if (pipefd[0] >= FD_SETSIZE || nonblock(pipefd[0]) || nonblock(pipefd[1])) {
        close(fd); close(pipefd[0]); close(pipefd[1]); goto open_failed;
    }
    pthread_mutex_lock(&m->lock);
    s->mux = m; s->sock = fd; s->wake_read = pipefd[0]; s->wake_write = pipefd[1];
    s->id = id; s->port = port; s->stopped = 0; s->head = 0; s->length = 0;
    s->send_credit = MUX_WINDOW; s->receive_credit = MUX_WINDOW;
    pthread_mutex_unlock(&m->lock);
    if (send_frame(m, FRACTURE_OPEN_OK, id, NULL, 0)) {
        pthread_mutex_lock(&m->lock); s->used = 0; pthread_mutex_unlock(&m->lock);
        close(fd); close(pipefd[0]); close(pipefd[1]); return -1;
    }
    result = pthread_attr_init(&attr);
    if (result) goto worker_failed;
    result = pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
    if (!result) result = pthread_attr_setstacksize(&attr, 65536);
    if (result) { pthread_attr_destroy(&attr); goto worker_failed; }
    pthread_mutex_lock(&m->lock);
    m->active++;
    result = pthread_create(&thread, &attr, stream_worker, s);
    if (result) m->active--;
    pthread_mutex_unlock(&m->lock);
    pthread_attr_destroy(&attr);
    if (!result) return 0;
worker_failed:
    pthread_mutex_lock(&m->lock); s->used = 0; pthread_mutex_unlock(&m->lock);
    close(fd); close(pipefd[0]); close(pipefd[1]);
    return send_error(m, id, 2);
open_failed:
    pthread_mutex_lock(&m->lock); s->used = 0; pthread_mutex_unlock(&m->lock);
    return send_error(m, id, 3);
}

static int accept_stream_frame(struct mux *m, const struct fracture_frame_header *h, const uint8_t *data)
{
    struct mux_stream *s = NULL;
    int i, invalid = 0;
    pthread_mutex_lock(&m->lock);
    for (i = 0; i < MUX_STREAMS; ++i)
        if (m->streams[i].used && m->streams[i].id == h->stream) { s = &m->streams[i]; break; }
    if (!s) {
        invalid = !(h->stream & 1) || h->stream > m->last_id;
    } else if (h->kind == FRACTURE_DATA) {
        size_t tail, first;
        if (s->stopped || h->length > s->receive_credit || s->length+h->length > MUX_WINDOW)
            invalid = 1;
        else {
            tail = (s->head+s->length) % MUX_WINDOW;
            first = MUX_WINDOW-tail;
            if (first > h->length) first = h->length;
            memcpy(s->queue+tail, data, first);
            memcpy(s->queue, data+first, h->length-first);
            s->length += h->length;
            s->receive_credit -= h->length;
            wake_stream(s);
        }
    } else if (h->kind == FRACTURE_CREDIT) {
        uint32_t n = (uint32_t)data[0] | (uint32_t)data[1]<<8 | (uint32_t)data[2]<<16 | (uint32_t)data[3]<<24;
        if (!n || n > MUX_WINDOW-s->send_credit) invalid = 1;
        else { s->send_credit += n; wake_stream(s); }
    } else if (h->kind == FRACTURE_CLOSE || h->kind == FRACTURE_ERROR) {
        s->stopped = 1; wake_stream(s);
    } else invalid = 1;
    pthread_mutex_unlock(&m->lock);
#ifdef FRACTURE_USB_DEBUG
    if (invalid) fprintf(stderr, "USB mux: invalid frame kind=%u stream=%u last=%u\n", h->kind, h->stream, m->last_id);
#endif
    return invalid ? -1 : 0;
}

/* Stop and join the previous host's streams before accepting reused IDs.
 * Old output is serialized ahead of RESET_OK, so a new host can discard it
 * until it receives its nonce. An incomplete input frame still fails closed. */
static int reset_session(struct mux *m, const uint8_t *nonce)
{
    int i;
    pthread_mutex_lock(&m->lock);
    for (i = 0; i < MUX_STREAMS; ++i) {
        if (m->streams[i].used) {
            m->streams[i].stopped = 1;
            wake_stream(&m->streams[i]);
        }
    }
    while (m->active && !m->failed) pthread_cond_wait(&m->stopped, &m->lock);
    if (m->failed) { pthread_mutex_unlock(&m->lock); return -1; }
    m->last_id = 0;
    pthread_mutex_unlock(&m->lock);
    return send_frame(m, FRACTURE_RESET_OK, 0, nonce, 4);
}

int fracture_mux_run_guarded(int input_fd, int output_fd, const char *local_address,
                             const uint16_t *ports, size_t port_count,
                             void (*guard)(int))
{
    struct mux *m;
    struct fracture_frame_reader reader;
    struct fracture_frame_header h;
    uint8_t payload[FRACTURE_FRAME_MAX_PAYLOAD];
    int result = -1, i;
    if (!local_address || !ports || !port_count || port_count > 16) { errno = EINVAL; return -1; }
    m = calloc(1, sizeof *m);
    if (!m) return -1;
    if (inet_pton(AF_INET, local_address, &m->address) != 1) { free(m); errno = EINVAL; return -1; }
    m->input_fd = input_fd; m->output_fd = output_fd; m->ports = ports; m->port_count = port_count;
    m->guard = guard;
    pthread_mutex_init(&m->lock, NULL); pthread_mutex_init(&m->output_lock, NULL);
    pthread_cond_init(&m->stopped, NULL);
    signal(SIGPIPE, SIG_IGN);
    fracture_frame_reader_init(&reader, input_fd);
    for (;;) {
        pthread_mutex_lock(&m->lock);
        i = m->failed;
        pthread_mutex_unlock(&m->lock);
        if (i || fracture_frame_read(&reader, &h, payload, sizeof payload)) {
#ifdef FRACTURE_USB_DEBUG
            fprintf(stderr, "USB mux: input stopped failed=%d errno=%d\n", i, errno);
#endif
            break;
        }
        if (h.kind == FRACTURE_OPEN) {
            uint16_t port = (uint16_t)((unsigned)payload[0] | (unsigned)payload[1]<<8);
            if (open_stream(m, h.stream, port)) {
#ifdef FRACTURE_USB_DEBUG
                fprintf(stderr, "USB mux: open failed stream=%u port=%u last=%u\n", h.stream, port, m->last_id);
#endif
                break;
            }
        } else if (h.kind == FRACTURE_RESET) {
            int reset_result;
            pthread_mutex_lock(&m->lock);
            guard_begin(m);
            pthread_mutex_unlock(&m->lock);
            reset_result = reset_session(m, payload);
            pthread_mutex_lock(&m->lock);
            guard_end(m);
            pthread_mutex_unlock(&m->lock);
            if (reset_result) break;
        } else if (h.kind == FRACTURE_RESET_OK) {
            break;
        } else if (h.kind == FRACTURE_PING) {
            if (send_frame(m, FRACTURE_PONG, 0, payload, 4)) break;
        } else if (h.kind != FRACTURE_PONG && accept_stream_frame(m, &h, payload)) break;
    }
    pthread_mutex_lock(&m->lock);
    guard_begin(m);
    pthread_mutex_unlock(&m->lock);
    fail_session(m);
    pthread_mutex_lock(&m->lock);
    while (m->active) pthread_cond_wait(&m->stopped, &m->lock);
    pthread_mutex_unlock(&m->lock);
    if (guard) guard(0);
    pthread_cond_destroy(&m->stopped); pthread_mutex_destroy(&m->output_lock); pthread_mutex_destroy(&m->lock);
    free(m);
    return result;
}

int fracture_mux_run(int input_fd, int output_fd, const char *local_address,
                     const uint16_t *ports, size_t port_count)
{
    return fracture_mux_run_guarded(input_fd, output_fd, local_address, ports, port_count, NULL);
}

"""Exercise the compiled echo worker and control reply without USB hardware."""
from pathlib import Path
import subprocess
import tempfile
import unittest

HERE = Path(__file__).resolve().parent


class EchoGadgetTests(unittest.TestCase):
    def test_control_reply_and_byte_stream(self):
        harness = r'''
#define main fracture_gadget_main
#include "echo_gadget.c"
#undef main
#include <sys/socket.h>
int main(void) {
    int sockets[2], out[2], in[2], status;
    unsigned char bytes[256], got[256], request[8] = {0x80,6,0xee,3,0,0,18,0};
    unsigned i;
    pid_t pid;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets)) return 1;
    if (serve_request(sockets[0], request)) return 2;
    if (read(sockets[1], got, 18) != 18 || got[0] != 18 || got[1] != 3 ||
        got[2] != 'M' || got[16] != 0x91) return 3;
    close(sockets[0]); close(sockets[1]);
    if (pipe(out) || pipe(in)) return 4;
    for (i=0;i<sizeof bytes;i++) bytes[i]=(unsigned char)i;
    pid = fork();
    if (pid < 0) return 5;
    if (!pid) { close(out[1]); close(in[0]); echo_worker(in[1],out[0]); }
    close(out[0]); close(in[1]);
    if (write(out[1],bytes,sizeof bytes) != sizeof bytes) return 6;
    close(out[1]);
    i = 0;
    while (i < sizeof got) {
        ssize_t n = read(in[0], got+i, sizeof got-i);
        if (n <= 0) return 7;
        i += (unsigned)n;
    }
    close(in[0]);
    if (waitpid(pid,&status,0) != pid || !WIFEXITED(status) || WEXITSTATUS(status)) return 8;
    if (memcmp(bytes,got,sizeof bytes)) return 9;
    pid = fork();
    if (pid < 0) return 10;
    if (!pid) { for (;;) pause(); }
    if (worker_exited(&pid) != 0) return 11;
    if (kill(pid, SIGTERM)) return 12;
    for (i=0;i<100;i++) {
        int exited=worker_exited(&pid);
        if (exited < 0) return 13;
        if (exited) return pid == -1 ? 0 : 14;
        usleep(10000);
    }
    return 15;
}
'''
        with tempfile.TemporaryDirectory(prefix='fracture-usb-echo-') as temp:
            c = Path(temp) / 'test.c'
            exe = Path(temp) / 'test'
            c.write_text(harness)
            subprocess.run(['cc','-std=gnu99','-Wall','-Wextra','-Werror','-I',str(HERE),
                            str(c),str(HERE/'echo_descriptors.c'),'-o',str(exe)],check=True)
            subprocess.run([str(exe)], check=True, timeout=5)


if __name__ == '__main__':
    unittest.main()

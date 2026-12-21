"""Exercise an opt-in, process-scoped mux lifecycle watchdog without USB."""
import fcntl
import os
import select
from pathlib import Path
import signal
import socket
import struct
import subprocess
import tempfile
import time
import unittest

HERE = Path(__file__).resolve().parent


def frame(kind, stream=0, payload=b''):
    return struct.pack('<4sBBHI', b'FUSB', 1, kind, stream, len(payload)) + payload


def read_exact(fd, size):
    out = b''
    deadline = time.monotonic() + 3
    while len(out) < size:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([fd], [], [], remaining)[0]:
            raise TimeoutError(f'mux returned {len(out)} of {size} expected bytes')
        part = os.read(fd, size - len(out))
        if not part:
            raise EOFError('short frame')
        out += part
    return out


class MuxWatchdogTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix='fracture-mux-watchdog-')
        root = Path(cls.temp.name)
        src = root / 'fixture.c'
        src.write_text('''#include "transport_mux.h"\n#include <signal.h>\n#include <stdlib.h>\n#include <unistd.h>\nstatic void guard(int armed) { alarm(armed ? 1 : 0); (void)write(2, armed ? "+" : "-", 1); }\nint main(int argc, char **argv) {\n uint16_t port; if (argc != 2) return 2;\n port = (uint16_t)strtoul(argv[1], 0, 10);\n signal(SIGALRM, SIG_DFL);\n (void)fracture_mux_run_guarded(0, 1, "127.0.0.1", &port, 1, guard);\n return 0;\n}\n''')
        cls.exe = root / 'fixture'
        subprocess.run(['cc', '-std=gnu99', '-Wall', '-Wextra', '-Werror', '-pthread',
                        '-I', str(HERE), str(src), str(HERE / 'transport_frame.c'),
                        str(HERE / 'transport_stream.c'), str(HERE / 'transport_mux.c'),
                        '-o', str(cls.exe)], check=True)

    @classmethod
    def tearDownClass(cls):
        cls.temp.cleanup()

    def setUp(self):
        self.listener = socket.socket()
        self.listener.bind(('127.0.0.1', 0))
        self.listener.listen(1)
        self.listener.settimeout(4)
        self.read_fd, self.write_fd = os.pipe()
        fcntl.fcntl(self.write_fd, fcntl.F_SETPIPE_SZ, 4096)
        self.proc = subprocess.Popen([str(self.exe), str(self.listener.getsockname()[1])],
                                     stdin=subprocess.PIPE, stdout=self.write_fd, stderr=subprocess.PIPE)
        self.addCleanup(self.cleanup_process)

    def cleanup_process(self):
        if self.proc.poll() is None:
            self.proc.kill()
        self.proc.wait()
        self.proc.stderr.close()
        if self.proc.stdin and not self.proc.stdin.closed:
            self.proc.stdin.close()
        if self.read_fd is not None:
            os.close(self.read_fd)
        os.close(self.write_fd)
        self.listener.close()

    def test_idle_is_not_timed_and_normal_reset_completes(self):
        self.proc.stdin.write(frame(9, payload=b'init'))
        self.proc.stdin.flush()
        self.assertEqual(read_exact(self.read_fd, 16), frame(10, payload=b'init'))
        self.assertEqual(read_exact(self.proc.stderr.fileno(), 2), b'+-')
        time.sleep(1.3)
        self.assertIsNone(self.proc.poll())
        self.proc.stdin.write(frame(9, payload=b'abcd'))
        self.proc.stdin.flush()
        self.assertEqual(read_exact(self.read_fd, 16), frame(10, payload=b'abcd'))
        self.proc.stdin.close()
        self.assertEqual(self.proc.wait(timeout=3), 0)

    def blocked_stream(self):
        port = self.listener.getsockname()[1]
        self.proc.stdin.write(frame(1, 1, struct.pack('<H', port)))
        self.proc.stdin.flush()
        service, _ = self.listener.accept()
        self.addCleanup(service.close)
        self.assertEqual(read_exact(self.read_fd, 12), frame(2, 1))
        # Fill the child's output pipe, then make its stream worker write.
        os.write(self.write_fd, b'x' * 4096)
        service.sendall(b'data')
        # OPEN_OK armed and disarmed the guard. The next arm comes from
        # the worker entering the output path with the pipe already full.
        self.assertEqual(read_exact(self.proc.stderr.fileno(), 3), b'+-+')

    def test_blocked_worker_reset_terminates_process(self):
        self.blocked_stream()
        self.proc.stdin.write(frame(9, payload=b'abcd'))
        self.proc.stdin.flush()
        self.assertEqual(self.proc.wait(timeout=4), -signal.SIGALRM)

    def test_blocked_output_without_reset_or_eof_is_bounded(self):
        self.blocked_stream()
        self.assertEqual(self.proc.wait(timeout=4), -signal.SIGALRM)

    def test_failed_worker_write_with_idle_input_is_bounded(self):
        port = self.listener.getsockname()[1]
        self.proc.stdin.write(frame(1, 1, struct.pack('<H', port)))
        self.proc.stdin.flush()
        with self.listener.accept()[0] as service:
            self.assertEqual(read_exact(self.read_fd, 12), frame(2, 1))
            os.close(self.read_fd)
            self.read_fd = None
            service.sendall(b'no reader')
            self.assertEqual(self.proc.wait(timeout=4), -signal.SIGALRM)

    def test_blocked_worker_drain_terminates_process(self):
        self.blocked_stream()
        self.proc.stdin.close()
        self.assertEqual(self.proc.wait(timeout=4), -signal.SIGALRM)


if __name__ == '__main__':
    unittest.main()

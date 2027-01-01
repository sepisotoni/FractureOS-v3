"""Exercise the C stream codec with real pipes and crossed packet boundaries."""
from pathlib import Path
import struct
import subprocess
import tempfile
import unittest

HERE = Path(__file__).resolve().parent


class TransportStreamTests(unittest.TestCase):
    def test_coalesced_frames_and_oversized_header(self):
        source = r'''
#include "transport_stream.h"
int main(void) {
    struct fracture_frame_reader reader;
    struct fracture_frame_header header;
    unsigned char payload[FRACTURE_FRAME_MAX_PAYLOAD];
    int i;
    fracture_frame_reader_init(&reader, 0);
    for (i = 0; i < 2; ++i) {
        if (fracture_frame_read(&reader, &header, payload, sizeof payload)) return 1;
        if (fracture_frame_write(1, &header, payload)) return 2;
    }
    return 0;
}
'''
        with tempfile.TemporaryDirectory(prefix='fracture-usb-stream-') as tmp:
            fixture = Path(tmp) / 'fixture.c'
            exe = Path(tmp) / 'fixture'
            fixture.write_text(source)
            subprocess.run(['cc', '-std=c99', '-Wall', '-Wextra', '-Werror', '-I', str(HERE),
                            str(fixture), str(HERE/'transport_frame.c'),
                            str(HERE/'transport_stream.c'), '-o', str(exe)], check=True)

            def frame(kind, stream, payload):
                return struct.pack('<4sBBHI', b'FUSB', 1, kind, stream, len(payload)) + payload

            for size in (52, 64, 180, 2036, 2047, 2048):
                with self.subTest(size=size):
                    wire = frame(3, 12, (bytes(range(256)) * 8)[:size])
                    wire += frame(3, 13, bytes(range(67))) if size != 180 else frame(5, 12, b'')
                    result = subprocess.run([str(exe)], input=wire, capture_output=True, timeout=5)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual(result.stdout, wire)
            invalid = struct.pack('<4sBBHI', b'FUSB', 1, 3, 12, 2049)
            result = subprocess.run([str(exe)], input=invalid, capture_output=True, timeout=5)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(result.stdout, b'')


if __name__ == '__main__':
    unittest.main()

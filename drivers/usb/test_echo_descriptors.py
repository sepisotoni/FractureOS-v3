"""Compare C gadget control responses with the independently parsed model."""
import pathlib
import subprocess
import tempfile
import unittest

import ms_os_descriptors as ms

HERE = pathlib.Path(__file__).resolve().parent


class EchoDescriptorTests(unittest.TestCase):
    def test_compiled_control_and_configuration(self):
        c_source = r'''
#include <stdio.h>
#include "echo_descriptors.h"
int main(void) {
    unsigned i;
    unsigned char b[142];
    struct fracture_usb_request r[] = {
        {0x80, 6, 0x3ee, 0, 255},
        {0xc0, 0x91, 0, 4, 255},
        {0xc1, 0x91, 0, 5, 255},
        {0xc1, 0x91, 0, 5, 10},
        {0xc1, 0x91, 0, 4, 255},
        {0x80, 6, 0x301, 0x409, 255},
        {0x80, 6, 0x302, 0x409, 255},
    };
    for (i=0; i<sizeof r/sizeof r[0]; ++i) {
        int n = fracture_usb_control(&r[i], b, sizeof b), j;
        if (n<0) { puts("-"); continue; }
        for (j=0; j<n; ++j) printf("%02x", b[j]);
        puts("");
    }
    fracture_usb_descriptors(b, 0x1234, 0x5678);
    for (i=0;i<54;++i) printf("%02x",b[i]);
    puts("");
    return 0;
}
'''
        with tempfile.TemporaryDirectory(prefix='fracture-usb-desc-') as temp:
            source = pathlib.Path(temp) / 'test.c'
            exe = pathlib.Path(temp) / 'test'
            source.write_text(c_source)
            subprocess.run(['cc', '-std=c99', '-Wall', '-Wextra', '-Werror',
                            '-I', str(HERE), str(source), str(HERE/'echo_descriptors.c'),
                            '-o', str(exe)], check=True)
            rows = subprocess.check_output([str(exe)], text=True).splitlines()
        self.assertEqual(bytes.fromhex(rows[0]), ms.os_string())
        self.assertEqual(bytes.fromhex(rows[1]), ms.compatible_id())
        self.assertEqual(bytes.fromhex(rows[2]), ms.extended_properties())
        self.assertEqual(bytes.fromhex(rows[3]), ms.extended_properties()[:10])
        self.assertEqual(rows[4], '-')
        self.assertEqual(bytes.fromhex(rows[5]), b'\x16\x03' + 'FractureOS'.encode('utf-16le'))
        self.assertEqual(bytes.fromhex(rows[6]), b'\x28\x03' + 'FractureOS USB test'.encode('utf-16le'))
        config = bytes.fromhex(rows[7])
        self.assertEqual(len(config), 54)
        self.assertEqual(config[44:48], b'\x34\x12\x78\x56')
        self.assertEqual(config[22:29], bytes.fromhex('07 05 01 02 40 00 00'))
        self.assertEqual(config[29:36], bytes.fromhex('07 05 82 02 40 00 00'))


if __name__ == '__main__':
    unittest.main()

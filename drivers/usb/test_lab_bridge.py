"""Exercise the private USB relay with a simulated packet endpoint."""
import queue
import socket
import threading
import unittest

import lab_bridge


class FakeUSB:
    def __init__(self):
        self.out = queue.Queue()
        self.incoming = queue.Queue()

    def transfer(self, endpoint, data):
        if endpoint == 1:
            self.out.put(data)
            return b''
        try:
            return self.incoming.get(timeout=0.05)
        except queue.Empty:
            return b''


class BridgeTests(unittest.TestCase):
    def test_authentication_and_bidirectional_packet_boundaries(self):
        client, server = socket.socketpair()
        self.addCleanup(client.close)
        self.addCleanup(server.close)
        usb = FakeUSB()
        token = b'x' * 32
        errors = []

        def run():
            try:
                lab_bridge.relay(server, usb, token)
            except Exception as exc:
                errors.append(exc)

        thread = threading.Thread(target=run)
        thread.start()
        client.settimeout(3)
        client.sendall(token[:3])
        client.sendall(token[3:] + bytes(range(160)))
        parts = []
        while sum(map(len, parts)) < 160:
            parts.append(usb.out.get(timeout=3))
        self.assertTrue(all(0 < len(x) <= 64 for x in parts))
        self.assertEqual(b''.join(parts), bytes(range(160)))
        usb.incoming.put(b'reply')
        self.assertEqual(client.recv(5), b'reply')
        client.shutdown(socket.SHUT_RDWR)
        thread.join(3)
        self.assertFalse(thread.is_alive())
        self.assertEqual(errors, [])

    def test_wrong_token_does_not_touch_usb(self):
        client, server = socket.socketpair()
        self.addCleanup(client.close)
        self.addCleanup(server.close)
        client.sendall(b'y' * 32)
        usb = FakeUSB()
        with self.assertRaisesRegex(RuntimeError, 'authentication failed'):
            lab_bridge.relay(server, usb, b'x' * 32)
        self.assertTrue(usb.out.empty())


if __name__ == '__main__':
    unittest.main()

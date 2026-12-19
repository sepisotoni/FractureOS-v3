#!/usr/bin/env python3
"""One-client, loopback-only USB bridge for private hardware experiments.

This is not a production transport. Run behind a loopback-bound SSH tunnel;
the client must send the 32-byte token before any USB traffic is forwarded.
"""
import argparse
import ctypes
import ctypes.util
import hmac
import re
import socket
import threading
from pathlib import Path

PACKET = 64
TIMEOUT = -7


class USBReaderStuck(RuntimeError):
    pass


class Descriptor(ctypes.Structure):
    _fields_ = [('length', ctypes.c_ubyte), ('type', ctypes.c_ubyte),
                ('usb', ctypes.c_uint16), ('device_class', ctypes.c_ubyte),
                ('subclass', ctypes.c_ubyte), ('protocol', ctypes.c_ubyte),
                ('ep0_size', ctypes.c_ubyte), ('vendor', ctypes.c_uint16),
                ('product', ctypes.c_uint16), ('device', ctypes.c_uint16),
                ('manufacturer', ctypes.c_ubyte), ('product_string', ctypes.c_ubyte),
                ('serial', ctypes.c_ubyte), ('configurations', ctypes.c_ubyte)]


class USB:
    def __init__(self, path, vendor, product):
        if not re.fullmatch(r'\d+-\d+(?:\.\d+)*', path):
            raise ValueError('invalid USB bus path')
        sysfs = Path('/sys/bus/usb/devices') / path
        if int((sysfs/'idVendor').read_text(), 16) != vendor or int((sysfs/'idProduct').read_text(), 16) != product:
            raise RuntimeError('USB identity does not match the requested device')
        bus, address = int((sysfs/'busnum').read_text()), int((sysfs/'devnum').read_text())
        library = ctypes.util.find_library('usb-1.0')
        if not library:
            raise RuntimeError('libusb is unavailable')
        self.lib = ctypes.CDLL(library)
        ptr = ctypes.c_void_p
        u8p = ctypes.POINTER(ctypes.c_ubyte)
        self.lib.libusb_init.argtypes = [ctypes.POINTER(ptr)]
        self.lib.libusb_get_device_list.argtypes = [ptr, ctypes.POINTER(ctypes.POINTER(ptr))]
        self.lib.libusb_get_device_list.restype = ctypes.c_ssize_t
        self.lib.libusb_get_bus_number.argtypes = [ptr]
        self.lib.libusb_get_bus_number.restype = ctypes.c_ubyte
        self.lib.libusb_get_device_address.argtypes = [ptr]
        self.lib.libusb_get_device_address.restype = ctypes.c_ubyte
        self.lib.libusb_get_device_descriptor.argtypes = [ptr, ctypes.POINTER(Descriptor)]
        self.lib.libusb_open.argtypes = [ptr, ctypes.POINTER(ptr)]
        self.lib.libusb_free_device_list.argtypes = [ctypes.POINTER(ptr), ctypes.c_int]
        self.lib.libusb_claim_interface.argtypes = [ptr, ctypes.c_int]
        self.lib.libusb_release_interface.argtypes = [ptr, ctypes.c_int]
        self.lib.libusb_close.argtypes = [ptr]
        self.lib.libusb_exit.argtypes = [ptr]
        self.lib.libusb_bulk_transfer.argtypes = [ptr, ctypes.c_ubyte, u8p, ctypes.c_int,
                                                  ctypes.POINTER(ctypes.c_int), ctypes.c_uint]
        self.context, self.handle = ptr(), ptr()
        self.claimed = False
        if self.lib.libusb_init(ctypes.byref(self.context)) != 0:
            raise RuntimeError('libusb initialization failed')
        devices = ctypes.POINTER(ptr)()
        count = self.lib.libusb_get_device_list(self.context, ctypes.byref(devices))
        try:
            try:
                if count < 0:
                    raise RuntimeError('USB enumeration failed')
                for i in range(count):
                    dev = devices[i]
                    if self.lib.libusb_get_bus_number(dev) != bus or self.lib.libusb_get_device_address(dev) != address:
                        continue
                    desc = Descriptor()
                    if self.lib.libusb_get_device_descriptor(dev, ctypes.byref(desc)) != 0 or (desc.vendor, desc.product) != (vendor, product):
                        raise RuntimeError('USB descriptor changed during discovery')
                    if self.lib.libusb_open(dev, ctypes.byref(self.handle)) != 0:
                        raise RuntimeError('could not open the test USB device')
                    break
                if not self.handle:
                    raise RuntimeError('test USB device disappeared')
                if self.lib.libusb_claim_interface(self.handle, 0) != 0:
                    raise RuntimeError('could not claim the test USB interface')
                self.claimed = True
            finally:
                if devices:
                    self.lib.libusb_free_device_list(devices, 1)
        except BaseException:
            self.close()
            raise

    def transfer(self, endpoint, data):
        size = len(data) if endpoint == 1 else PACKET
        buf = (ctypes.c_ubyte * size)()
        if endpoint == 1:
            buf[:] = data
        moved = ctypes.c_int()
        result = self.lib.libusb_bulk_transfer(self.handle, endpoint, buf, size, ctypes.byref(moved), 1000)
        if moved.value < 0 or moved.value > size:
            raise RuntimeError('invalid USB transfer length')
        if endpoint == 1:
            if result or moved.value != size:
                raise RuntimeError('USB write failed or was incomplete')
            return b''
        if result not in (0, TIMEOUT):
            raise RuntimeError('USB read failed: %d' % result)
        return bytes(buf[:moved.value])

    def close(self):
        if self.claimed:
            self.lib.libusb_release_interface(self.handle, 0)
            self.claimed = False
        if self.handle:
            self.lib.libusb_close(self.handle)
            self.handle = ctypes.c_void_p()
        if self.context:
            self.lib.libusb_exit(self.context)
            self.context = ctypes.c_void_p()


def relay(connection, usb, token):
    connection.settimeout(5)
    received = bytearray()
    while len(received) < len(token):
        data = connection.recv(len(token) - len(received))
        if not data:
            raise RuntimeError('incomplete bridge authentication')
        received.extend(data)
    if not hmac.compare_digest(received, token):
        raise RuntimeError('bridge authentication failed')
    connection.settimeout(1)
    stopped = threading.Event()
    errors = []

    def read_usb():
        try:
            while not stopped.is_set():
                data = usb.transfer(0x82, b'')
                if data:
                    connection.sendall(data)
        except (OSError, RuntimeError) as exc:
            errors.append(exc)
        finally:
            stopped.set()
            try:
                connection.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass

    worker = threading.Thread(target=read_usb, daemon=True)
    worker.start()
    try:
        while not stopped.is_set():
            try:
                data = connection.recv(4096)
            except socket.timeout:
                continue
            if not data:
                break
            for offset in range(0, len(data), PACKET):
                usb.transfer(1, data[offset:offset+PACKET])
    finally:
        stopped.set()
        worker.join(3)
        if worker.is_alive():
            raise USBReaderStuck('USB reader did not stop; leaving its handle to process cleanup')
    if errors:
        raise RuntimeError('USB bridge failed: %s' % errors[0])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bus-path', required=True)
    parser.add_argument('--vendor', required=True, type=lambda x: int(x, 0))
    parser.add_argument('--product', required=True, type=lambda x: int(x, 0))
    parser.add_argument('--port', type=int, required=True)
    parser.add_argument('--token-file', type=Path, required=True)
    args = parser.parse_args()
    if not 1 <= args.vendor <= 65535 or not 1 <= args.product <= 65535 or not 1 <= args.port <= 65535:
        parser.error('invalid USB identity or port')
    token = args.token_file.read_bytes()
    if len(token) != 32:
        parser.error('token file must contain exactly 32 bytes')
    usb = USB(args.bus_path, args.vendor, args.product)
    stuck = False
    try:
        with socket.socket() as server:
            server.bind(('127.0.0.1', args.port))
            server.listen(1)
            server.settimeout(90)
            print('Private USB bridge ready', flush=True)
            with server.accept()[0] as connection:
                relay(connection, usb, token)
    except USBReaderStuck:
        stuck = True
        raise
    finally:
        if not stuck:
            usb.close()


if __name__ == '__main__':
    main()

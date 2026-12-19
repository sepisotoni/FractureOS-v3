"""Experimental Microsoft OS 1.0 descriptors for a full-speed WinUSB gadget."""
import struct
import uuid

VENDOR_REQUEST = 0x91
INTERFACE_GUID = "{F232E7CD-4322-47C6-B184-1E57B41C6D09}"


def os_string():
    return bytes((18, 3)) + "MSFT100".encode("utf-16le") + bytes((VENDOR_REQUEST, 0))


def compatible_id():
    header = struct.pack("<IHHB7x", 40, 0x100, 4, 1)
    function = struct.pack("<BB8s8s6x", 0, 1, b"WINUSB", b"")
    return header + function


def extended_properties():
    uuid.UUID(INTERFACE_GUID.strip("{}"))
    name = ("DeviceInterfaceGUID\0").encode("utf-16le")
    value = (INTERFACE_GUID + "\0").encode("utf-16le")
    prop = struct.pack("<IIH", 14 + len(name) + len(value), 1, len(name))
    prop += name + struct.pack("<I", len(value)) + value
    return struct.pack("<IHHH", 10 + len(prop), 0x100, 5, 1) + prop


def response(request_type, request, value, index, length):
    """Return a descriptor prefix, or None for requests handled elsewhere."""
    if not 0 <= length <= 65535:
        raise ValueError("invalid USB length")
    if (request_type, request, value) == (0x80, 6, 0x03EE) and index == 0:
        result = os_string()
    elif (request_type, request, value, index) == (0xC0, VENDOR_REQUEST, 0, 4):
        result = compatible_id()
    elif request_type in (0xC0, 0xC1) and (request, value, index) == (VENDOR_REQUEST, 0, 5):
        result = extended_properties()
    else:
        return None
    return result[:length]

"""Recompress a gzip payload while retaining its original header bytes."""
import gzip
import struct
import zlib


def header_end(data):
    if len(data) < 18 or data[:3] != b'\x1f\x8b\x08' or data[3] & 0xe0:
        raise ValueError('invalid gzip header')
    flags = data[3]
    position = 10
    if flags & 4:
        if position + 2 > len(data) - 8:
            raise ValueError('truncated gzip extra length')
        size = struct.unpack_from('<H', data, position)[0]
        position += 2 + size
        if position > len(data) - 8:
            raise ValueError('truncated gzip extra field')
    for flag in (8, 16):
        if flags & flag:
            end = data.find(b'\0', position, len(data) - 8)
            if end < 0:
                raise ValueError('unterminated gzip header field')
            position = end + 1
    if flags & 2:
        position += 2
    if position > len(data) - 8:
        raise ValueError('truncated gzip header checksum')
    return position


def recompress(original, payload):
    """Return one gzip member with the original header and a new payload.

    The caller must check whether the target accepts the resulting DEFLATE
    stream. This function does not create or install firmware.
    """
    end = header_end(original)
    # Validate the input stream, including header CRC (when present), trailer,
    # and compressed data before relying on its metadata.
    decoder = zlib.decompressobj(31)
    decoder.decompress(original)
    if not decoder.eof or decoder.unused_data:
        raise ValueError('expected exactly one complete gzip member')
    compressor = zlib.compressobj(level=6, wbits=-15)
    body = compressor.compress(payload) + compressor.flush()
    trailer = struct.pack('<II', zlib.crc32(payload), len(payload) & 0xffffffff)
    result = original[:end] + body + trailer
    if gzip.decompress(result) != payload:
        raise ValueError('gzip round trip failed')
    return result

import struct
import sys
import zipfile
import zlib


def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))


def page_png(color):
    width, height = 96, 144
    header = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    row = b"\0" + bytes(color) * width
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", header)
        + chunk(b"IDAT", zlib.compress(row * height))
        + chunk(b"IEND", b"")
    )


with zipfile.ZipFile(sys.argv[1], "w") as archive:
    for number, color in enumerate([(126, 78, 161), (46, 113, 154), (42, 117, 102)], start=1):
        archive.writestr(f"{number:02}.png", page_png(color))

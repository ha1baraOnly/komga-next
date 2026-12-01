#!/usr/bin/env python3
"""Regenerate the synthetic image archives described in README.md."""

import os
from pathlib import Path
import struct
import subprocess
import tempfile
import zlib


def chunk(kind: bytes, payload: bytes) -> bytes:
    return struct.pack(">I", len(payload)) + kind + payload + struct.pack(">I", zlib.crc32(kind + payload))


def image_bytes(page: int) -> bytes:
    # Each scanline starts with PNG filter 0. Color varies by pixel and page.
    scanlines = b"".join(
        b"\0" + b"".join(bytes((x * 5, y * 5, page * 80)) for x in range(48))
        for y in range(48)
    )
    header = struct.pack(">IIBBBBB", 48, 48, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(scanlines)) + chunk(b"IEND", b"")


def main() -> None:
    output_dir = Path(__file__).resolve().parent
    rar = os.environ.get("RAR", "rar")
    sevenzip = os.environ.get("SEVENZIP", "7z")
    with tempfile.TemporaryDirectory() as work_dir:
        names = []
        for page in range(1, 4):
            path = Path(work_dir) / f"page-{page}.png"
            path.write_bytes(image_bytes(page))
            os.utime(path, (946684800, 946684800))
            names.append(path.name)

        for version in (4, 5):
            for solid in (False, True):
                suffix = "-solid" if solid else ""
                output = output_dir / f"rar{version}{suffix}.rar"
                output.unlink(missing_ok=True)
                subprocess.run(
                    [rar, "a", "-cfg-", "-idq", f"-ma{version}", "-m3", "-s" if solid else "-s-", str(output), *names],
                    cwd=work_dir,
                    check=True,
                )

        nested_dir = Path(work_dir) / "folder"
        nested_dir.mkdir()
        for path in (Path(work_dir) / "root.png", nested_dir / "nested.png"):
            path.write_bytes(image_bytes(1))
            os.utime(path, (946684800, 946684800))
        os.utime(nested_dir, (946684800, 946684800))
        output = output_dir / "rar5-directories.rar"
        output.unlink(missing_ok=True)
        subprocess.run(
            [rar, "a", "-cfg-", "-idq", "-ma5", str(output), "root.png", "folder"],
            cwd=work_dir,
            check=True,
        )

        output = output_dir / "7zip.7z"
        output.unlink(missing_ok=True)
        subprocess.run(
            [sevenzip, "a", "-t7z", "-m0=LZMA2:d=64k", "-ms=on", "-mhc=off", "-mtm=off", "-mta=off", "-mtc=off", str(output), *names],
            cwd=work_dir,
            check=True,
        )


if __name__ == "__main__":
    main()

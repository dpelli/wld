#!/usr/bin/env python3
"""Generate placeholder PWA icons (stdlib only, no Pillow).

Writes public/icon-192.png, public/icon-512.png and public/icon.svg:
an emerald (#065f46) square with a white water drop over a wavy ground line.
The artwork stays inside the central 80% so the PNGs also work as maskable icons.
"""

from __future__ import annotations

import math
import struct
import zlib
from pathlib import Path

PUBLIC = Path(__file__).resolve().parent.parent / "public"
BG = (6, 95, 70)
FG = (255, 255, 255)
ACCENT = (167, 243, 208)  # emerald-200


def inside_drop(x: float, y: float) -> bool:
    """Unit coordinates (0..1). Drop: circle bottom + pointed top."""
    cx, cy, r = 0.5, 0.56, 0.2
    if (x - cx) ** 2 + (y - cy) ** 2 <= r * r:
        return True
    tip_y = 0.2
    if tip_y <= y <= cy:
        # straight sides from the tip to the circle's tangent points
        t = (y - tip_y) / (cy - tip_y)
        half = r * math.sin(math.acos(0)) * t  # widens linearly to r at cy
        return abs(x - cx) <= half
    return False


def inside_wave(x: float, y: float) -> bool:
    base = 0.84 + 0.018 * math.sin(x * math.tau * 2.2)
    return base - 0.025 <= y <= base + 0.025 and 0.18 <= x <= 0.82


def pixel(x: float, y: float):
    if inside_drop(x, y):
        return FG
    if inside_wave(x, y):
        return ACCENT
    return BG


def render(size: int, ss: int = 4) -> bytes:
    rows = []
    for py in range(size):
        row = bytearray([0])  # filter type 0
        for px in range(size):
            acc = [0, 0, 0]
            for sy in range(ss):
                for sx in range(ss):
                    c = pixel((px + (sx + 0.5) / ss) / size, (py + (sy + 0.5) / ss) / size)
                    acc[0] += c[0]
                    acc[1] += c[1]
                    acc[2] += c[2]
            n = ss * ss
            row += bytes((acc[0] // n, acc[1] // n, acc[2] // n, 255))
        rows.append(bytes(row))
    raw = b"".join(rows)

    def chunk(tag: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")


SVG = """<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">
  <rect width="100" height="100" rx="18" fill="#065f46"/>
  <path d="M50 20 L70 56 A20 20 0 1 1 30 56 Z" fill="#fff"/>
  <path d="M18 84 Q 29 80 40 84 T 62 84 T 82 84" stroke="#a7f3d0" stroke-width="5" fill="none" stroke-linecap="round"/>
</svg>
"""


def main() -> None:
    PUBLIC.mkdir(exist_ok=True)
    for size in (192, 512):
        (PUBLIC / f"icon-{size}.png").write_bytes(render(size, ss=3 if size > 256 else 4))
    (PUBLIC / "icon.svg").write_text(SVG, encoding="utf-8")
    print("Wrote public/icon-192.png, public/icon-512.png, public/icon.svg")


if __name__ == "__main__":
    main()

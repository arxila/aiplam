# =========================================================================
#
#   Copyright (c) 2026 Arxila OSS (https://arxila.io)
#
#   Licensed under the Apache License, Version 2.0 (the "License");
#   you may not use this file except in compliance with the License.
#   You may obtain a copy of the License at
#
#       http://www.apache.org/licenses/LICENSE-2.0
#
#   Unless required by applicable law or agreed to in writing, software
#   distributed under the License is distributed on an "AS IS" BASIS,
#   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
#   implied. See the License for the specific language governing
#   permissions and limitations under the License.
#
# =========================================================================
#
# Makes the variants of aiplam's logo in artwork/logo-<date>/, as Arxila's own artwork (arxila-org, artwork/):
#
#   svg/aiplam-logo.svg, aiplam-logo-small.svg   the logo (the sources: drawn by hand), and its small version, with
#                                                a heavier spine and a larger sparkle, for 16 to 32 pixels
#   svg/aiplam-logo-tile*.svg                    the logo on a rounded navy tile (-small: the small logo), and on a
#                                                square one, with the margins of arxila-symbol-tile.svg
#   png/<name>-<size>.png                        each of them, 16 to 1024 pixels (up to 32: the small version)
#   favicon.ico                                  the small logo on the rounded tile, 16 and 32 pixels
#
# Run it again after the logo changes: python3 scripts/make-artwork.py [artwork/logo-<date>]. It needs macOS (sips
# renders the SVG files).
#
import os
import re
import struct
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
NAVY = "#1F2B3D"
SIZES = [16, 32, 48, 64, 128, 256, 512, 1024]
SMALL_UP_TO = 32


def on_tile(logo, rounded):
    """The logo, on a navy tile with the margins of Arxila's (arxila-symbol-tile.svg in arxila-org's artwork)."""
    inner = re.search(r"<title>[^<]*</title>(.*)</svg>", logo, re.S).group(1).strip()
    radius = ' rx="56"' if rounded else ""
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 260 260" width="260" height="260" role="img" '
            f'aria-label="aiplam"><title>aiplam</title><rect width="260" height="260"{radius} fill="{NAVY}"/>'
            f'<g transform="translate(32 32) scale(0.98)">{inner}</g></svg>\n')


def png(svg_file, size, target):
    """The SVG file rendered as a PNG file of size x size pixels, by sips."""
    subprocess.run(["sips", "-s", "format", "png", "-z", str(size), str(size), svg_file, "--out", target],
                   check=True, stdout=subprocess.DEVNULL)


def ico(images):
    """An ICO file holding PNG images (sizes and bytes): every browser reads them since Windows Vista."""
    header = struct.pack("<HHH", 0, 1, len(images))
    offset = len(header) + 16 * len(images)
    entries, data = b"", b""
    for size, image in images:
        entries += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(image), offset + len(data))
        data += image
    return header + entries + data


def main():
    if sys.platform != "darwin":
        sys.exit("make-artwork.py needs macOS (sips)")
    folders = sorted(f for f in os.listdir(os.path.join(ROOT, "artwork")) if f.startswith("logo-"))
    folder = sys.argv[1] if len(sys.argv) > 1 else os.path.join(ROOT, "artwork", folders[-1])
    svg, out = os.path.join(folder, "svg"), os.path.join(folder, "png")
    os.makedirs(out, exist_ok=True)

    def read(name):
        with open(os.path.join(svg, name), encoding="utf-8") as f:
            return f.read()

    def write(name, text):
        with open(os.path.join(svg, name), "w", encoding="utf-8") as f:
            f.write(text)

    full, small = read("aiplam-logo.svg"), read("aiplam-logo-small.svg")
    write("aiplam-logo-tile.svg", on_tile(full, rounded=True))
    write("aiplam-logo-tile-small.svg", on_tile(small, rounded=True))
    write("aiplam-logo-tile-square.svg", on_tile(full, rounded=False))
    write("aiplam-logo-tile-square-small.svg", on_tile(small, rounded=False))
    for name in ["aiplam-logo", "aiplam-logo-tile", "aiplam-logo-tile-square"]:
        for size in SIZES:
            source = f"{name}-small.svg" if size <= SMALL_UP_TO else f"{name}.svg"
            png(os.path.join(svg, source), size, os.path.join(out, f"{name}-{size}.png"))
    images = []
    for size in (16, 32):
        with open(os.path.join(out, f"aiplam-logo-tile-{size}.png"), "rb") as f:
            images.append((size, f.read()))
    with open(os.path.join(folder, "favicon.ico"), "wb") as f:
        f.write(ico(images))
    print(f"{os.path.relpath(folder, ROOT)}: svg/, png/ ({3 * len(SIZES)} images), favicon.ico")


if __name__ == "__main__":
    main()

"""Draws the add-on's pictures: the cat's turn frames and the page's bubbles.

Run: python3 tools/draw.py assets. The cat's grid is the reference sheet's: 37 by 21
pixels, each 14 wide and 22 tall (the sheet's pixels are not square). Full frames
carry ears, whiskers and nose; mouth_* frames carry only a mouth, drawn by the
device over reply_face as the voice gets louder. Bubbles are 1280 by 800 (a Show 8's
screen) in 10 px blocks; main.go's text boxes sit inside them, so move both together.
"""
import struct
import sys
import zlib
from pathlib import Path

W, H, SX, SY = 37, 21, 14, 22
GREEN = (125, 227, 142, 255)
L_EYE, R_EYE = 8, 22  # first column of each eye
EYE_TOP = 9


def png(width, height, color, path):
    """Writes an RGBA PNG; color(x, y) gives each pixel's (r, g, b, a)."""
    rows = []
    for y in range(height):
        row = bytearray([0])
        for x in range(width):
            row += bytes(color(x, y))
        rows.append(bytes(row))

    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))

    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    path.write_bytes(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
                     + chunk(b"IDAT", zlib.compress(b"".join(rows), 9)) + chunk(b"IEND", b""))


def frame_png(pixels, path):
    png(W * SX, H * SY, lambda x, y: GREEN if (x // SX, y // SY) in pixels else (0, 0, 0, 0), path)


def art(text, x0, y0):
    """Pixels of an ASCII drawing ('#' set) with its top-left at x0, y0."""
    return {(x0 + x, y0 + y) for y, line in enumerate(text.strip("\n").split("\n"))
            for x, ch in enumerate(line) if ch == "#"}


def mirror(points):
    return {(W - 1 - x, y) for x, y in points}


EAR = art("""
##
####
######
#######
#########
##########
####
###
#
""", 3, 0)
WHISKERS = art("""
####
....##
......
######
""", 0, 13)
NOSE = art("""
###
.#
""", 17, 14)
BASE = EAR | mirror(EAR) | WHISKERS | mirror(WHISKERS) | NOSE

EYES = {
    "open": """
.#####.
#...#.#
#.....#
#.....#
.#####.
""",
    "closed": """
.......
.......
.......
#######
""",
    "happy": """
.......
.#####.
#.....#
""",
    "grumpy": """
.....##
#####..
#.....#
#.....#
.#####.
""",
    "squint": """
.......
.......
#######
#.....#
.#####.
""",
    "wink": """
.......
....###
.###...
....###
""",
}


def eyes(left, right):
    p = art(EYES[left], L_EYE, EYE_TOP)
    r = art(EYES[right], R_EYE, EYE_TOP)
    # The highlight stays top right in both eyes; shapes with a slant mirror for the right eye.
    if right in ("happy", "grumpy", "squint", "closed"):
        r = {(R_EYE + 6 - (x - R_EYE), y) for x, y in r}
    return p | r


MOUTHS = {
    "w": art("""
#...#...#
.###.###.
""", 14, 17),
    "o": art("""
.###.
#...#
#...#
.###.
""", 16, 17),
    "flat": art("""
#########
.#.....#.
..#####..
""", 14, 17),
    "open": art("""
#########
#.......#
.#.....#.
..#####..
""", 14, 17),
    "big": art("""
###########
#.........#
.#..###..#.
..#######..
""", 13, 17),
    "frown": art("""
..#####..
.#.....#.
""", 14, 18),
    "wavy": art("""
..#......
...###...
......##.
""", 14, 17),
}


def face(left, right, mouth):
    return BASE | eyes(left, right) | (MOUTHS[mouth] if mouth else set())


FRAMES = {
    "listen": face("open", "open", "w"),
    "blink": face("closed", "closed", "w"),
    "think": face("open", "squint", "wavy"),
    "think_o": face("open", "open", "o"),
    "reply_face": face("open", "open", None),
    "happy": face("happy", "happy", "w"),
    "wink": face("open", "wink", "w"),
    "sad": face("grumpy", "grumpy", "frown"),
    "mouth_0": MOUTHS["w"],
    "mouth_1": MOUTHS["flat"],
    "mouth_2": MOUTHS["open"],
    "mouth_3": MOUTHS["big"],
}

# Bubbles, in 10 px blocks of a 128 by 80 block screen.
BLOCK, BW, BH = 10, 128, 80
GROUND = (6, 20, 10, 255)
FILL = (13, 38, 20, 255)
DIM = (79, 157, 92, 255)


def rounded(x0, y0, x1, y1, cut):
    """Blocks of a rectangle (inclusive) with its corners cut in steps, cut blocks deep."""
    out = set()
    for x in range(x0, x1 + 1):
        for y in range(y0, y1 + 1):
            dx, dy = min(x - x0, x1 - x), min(y - y0, y1 - y)
            if dx + dy >= cut:
                out.add((x, y))
    return out


def bubble(x0, y0, x1, y1):
    """The border and the inside of a pixel bubble."""
    outer = rounded(x0, y0, x1, y1, 2)
    inner = rounded(x0 + 1, y0 + 1, x1 - 1, y1 - 1, 1)
    return outer - inner, inner


def arrow(tip_x, tip_y, toward):
    """A hollow pixel arrow 5 blocks deep, its base on a bubble's border: border and inside blocks."""
    edge, inside = set(), set()
    for depth in range(5):
        half = 4 - depth
        for k in range(-half, half + 1):
            along = tip_x - 4 + depth if toward == "right" else tip_y - 4 + depth
            cell = (along, tip_y + k) if toward == "right" else (tip_x + k, along)
            (edge if abs(k) == half else inside).add(cell)
    return edge, inside


def page(path, border, inside, border_color, fill_color):
    def color(x, y):
        b = (x // BLOCK, y // BLOCK)
        return border_color if b in border else fill_color if b in inside else GROUND
    png(BW * BLOCK, BH * BLOCK, color, path)


# The reply: a solid bubble on the left, its arrow toward the cat.
REPLY_BOX = (6, 23, 68, 57)
# Listening: the same bubble, hollow and dimmer, its arrow down toward whoever speaks.
# Thinking: the words heard stay in their bubble, and a small bubble of dots above it is joined to
# the cat's head by two dots.
THINK_BOX = (40, 4, 64, 15)


def bubbles(out):
    border, inside = bubble(*REPLY_BOX)
    edge, a_in = arrow(72, 40, "right")
    page(out / "reply.png", (border - a_in) | edge, inside | a_in, GREEN, FILL)
    edge, a_in = arrow(16, 61, "down")
    heard_border, heard_inside = (border - a_in) | edge, inside | a_in
    page(out / "listen.png", heard_border, heard_inside, DIM, GROUND)
    t_border, t_inside = bubble(*THINK_BOX)
    dots = {(66, 17), (67, 17), (66, 18), (67, 18), (69, 20)}

    def think(x, y):
        b = (x // BLOCK, y // BLOCK)
        if b in t_border or b in dots:
            return GREEN
        if b in t_inside:
            return FILL
        return DIM if b in heard_border else GROUND
    png(BW * BLOCK, BH * BLOCK, think, out / "think.png")


if __name__ == "__main__":
    root = Path(sys.argv[1])
    turn, pages = root / "turn", root / "page"
    for d in (turn, pages):
        d.mkdir(parents=True, exist_ok=True)
        for old in d.glob("*.png"):
            old.unlink()
    for name, pixels in FRAMES.items():
        assert all(0 <= x < W and 0 <= y < H for x, y in pixels), name
        frame_png(pixels, turn / f"{name}.png")
    bubbles(pages)
    print(len(FRAMES), "frames and 3 bubbles in", root)

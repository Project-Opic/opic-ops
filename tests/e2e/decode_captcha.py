#!/usr/bin/env python3
"""Decode the opic-techbase 5x7 dot-matrix SVG captcha."""
import base64
import json
import re
import sys
import urllib.request

GLYPHS = {
    '2': "01110,10001,00001,00010,00100,01000,11111",
    '3': "11110,00001,00001,01110,00001,00001,11110",
    '4': "00010,00110,01010,10010,11111,00010,00010",
    '5': "11111,10000,11110,00001,00001,10001,01110",
    '6': "00110,01000,10000,11110,10001,10001,01110",
    '7': "11111,00001,00010,00100,01000,01000,01000",
    '8': "01110,10001,10001,01110,10001,10001,01110",
    '9': "01110,10001,10001,01111,00001,00010,01100",
    'A': "01110,10001,10001,11111,10001,10001,10001",
    'B': "11110,10001,10001,11110,10001,10001,11110",
    'C': "01110,10001,10000,10000,10000,10001,01110",
    'D': "11110,10001,10001,10001,10001,10001,11110",
    'E': "11111,10000,10000,11110,10000,10000,11111",
    'F': "11111,10000,10000,11110,10000,10000,10000",
    'G': "01110,10001,10000,10111,10001,10001,01111",
    'H': "10001,10001,10001,11111,10001,10001,10001",
    'J': "00111,00010,00010,00010,00010,10010,01100",
    'K': "10001,10010,10100,11000,10100,10010,10001",
    'M': "10001,11011,10101,10101,10001,10001,10001",
    'N': "10001,10001,11001,10101,10011,10001,10001",
    'P': "11110,10001,10001,11110,10000,10000,10000",
    'Q': "01110,10001,10001,10001,10101,10010,01101",
    'R': "11110,10001,10001,11110,10100,10010,10001",
    'S': "01111,10000,10000,01110,00001,00001,11110",
    'T': "11111,00100,00100,00100,00100,00100,00100",
    'U': "10001,10001,10001,10001,10001,10001,01110",
    'V': "10001,10001,10001,10001,10001,01010,00100",
    'W': "10001,10001,10001,10101,10101,11011,10001",
    'X': "10001,10001,01010,00100,01010,10001,10001",
    'Y': "10001,10001,01010,00100,00100,00100,00100",
    'Z': "11111,00001,00010,00100,01000,10000,11111",
    '?': "01110,10001,00001,00110,00100,00000,00100",
}

RUN_RE = re.compile(r'M(-?\d+) (-?\d+)h(-?\d+)v(-?\d+)h-?\d+z')


def decode_svg(svg: str) -> str:
    paths = re.findall(r'<path d="([^"]+)"/>', svg)
    out = []
    for idx, d in enumerate(paths):
        x0 = 10 + idx * 26
        runs = []
        for m in RUN_RE.finditer(d):
            x, y, w, h = (int(v) for v in m.groups())
            runs.append((x, y, w))
        if not runs:
            out.append('?')
            continue
        y0 = min(y for _, y, _ in runs)
        grid = [['0'] * 5 for _ in range(7)]
        for x, y, w in runs:
            col = round((x - x0) / 3)
            row = round((y - y0) / 3)
            for c in range(col, col + max(1, round(w / 3))):
                if 0 <= row < 7 and 0 <= c < 5:
                    grid[row][c] = '1'
        rows = ','.join(''.join(r) for r in grid)
        match = next((ch for ch, pat in GLYPHS.items() if pat == rows), '?')
        out.append(match)
    return ''.join(out)


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else 'https://techbase.opic-dev.ccoe.vip'
    ua = 'opic-browse-test/1.0'
    req = urllib.request.Request(base + '/api/auth/captcha', headers={'User-Agent': ua})
    with urllib.request.urlopen(req, timeout=15, context=None) as r:
        body = json.load(r)
    data = body['data']
    svg = base64.b64decode(data['image'].split(',', 1)[1]).decode()
    code = decode_svg(svg)
    print(json.dumps({'captcha_id': data['captcha_id'], 'code': code}))


if __name__ == '__main__':
    main()

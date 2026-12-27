# SPDX-License-Identifier: GPL-2.0-or-later
"""Fill in the pictures of Commander's window on the project site.

Usage: python3 .github/scripts/shots.py [--check] <site folder>

shots.json in the site folder lists the pictures in the order of the
carousel. To change one, replace its files in img/ or edit its entry, and
run this script. Every entry has:

  id       short name for links: lowercase letters, digits and dashes
  picture  file name in img/ without .png; <picture>.png is the dark theme,
           <picture>-light.png the light one (optional: without it the dark
           picture is used for both)
  tab      name in the list next to the carousel
  title    heading under the picture
  text     what the visitor sees, one to three sentences
  alt      the picture in words, for people who can't see it
  carousel optional; false keeps the picture out of the carousel, for use
           on another page only

Two kinds of places in the pages are filled in:

  <!-- shots:begin --> ... <!-- shots:end -->            the carousel
  <!-- shot:ID:begin --> ... <!-- shot:ID:end -->        one picture

The size of each picture is read from the file. The Pages workflow runs
this script too, so a published page always follows shots.json. When
something is wrong no page is changed and the script says what, and ends
with status 1. --check changes nothing and ends with status 1 when a page
does not match shots.json.
"""

import html
import json
import os
import re
import struct
import sys

NAME = re.compile(r"[a-z0-9]+(-[a-z0-9]+)*")
CAROUSEL = re.compile(r"(<!-- shots:begin -->).*?(<!-- shots:end -->)", re.S)
SINGLE = re.compile(r"(<!-- shot:([a-z0-9-]+):begin -->).*?(<!-- shot:\2:end -->)", re.S)
TEXTS = ("tab", "title", "text", "alt")
KEYS = {"id", "picture", "carousel", *TEXTS}

HINT = ('<span class="zoom-hint" aria-hidden="true"><svg viewBox="0 0 24 24">'
        '<path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></svg>Enlarge</span>')


class ShotsError(Exception):
    """What is wrong with shots.json, a picture or a page."""


def png_size(path):
    """Width and height from the header of a PNG file."""
    with open(path, "rb") as f:
        head = f.read(24)
    if len(head) < 24 or head[:8] != b"\x89PNG\r\n\x1a\n" or head[12:16] != b"IHDR":
        raise ShotsError(f"{os.path.basename(path)} is not a PNG file.")
    return struct.unpack(">II", head[16:24])


def load(site):
    """The entries of shots.json, checked, with their files and sizes."""
    try:
        with open(os.path.join(site, "shots.json"), encoding="utf-8") as f:
            shots = json.load(f)
    except (OSError, ValueError) as err:
        raise ShotsError(f"shots.json could not be read: {err}") from err
    if not isinstance(shots, list) or not shots:
        raise ShotsError("shots.json has no list of pictures.")
    seen = set()
    for n, shot in enumerate(shots, 1):
        if not isinstance(shot, dict):
            raise ShotsError(f"Picture {n} in shots.json is not an object.")
        where = f"Picture {n} ({shot.get('id')}) in shots.json"
        unknown = set(shot) - KEYS
        if unknown:
            raise ShotsError(f"{where} has unknown fields: {', '.join(sorted(unknown))}.")
        for key in ("id", "picture"):
            if not isinstance(shot.get(key), str) or not NAME.fullmatch(shot[key]):
                raise ShotsError(f"{where} needs '{key}' in lowercase letters, digits and dashes.")
        for key in TEXTS:
            if not isinstance(shot.get(key), str) or not shot[key].strip():
                raise ShotsError(f"{where} needs a '{key}'.")
        if not isinstance(shot.get("carousel", True), bool):
            raise ShotsError(f"{where} needs true or false for 'carousel'.")
        if shot["id"] in seen:
            raise ShotsError(f"{where} uses an id twice.")
        seen.add(shot["id"])
        dark = f"{shot['picture']}.png"
        light = f"{shot['picture']}-light.png"
        if not os.path.isfile(os.path.join(site, "img", dark)):
            raise ShotsError(f"{where} needs img/{dark}, which is missing.")
        if not os.path.isfile(os.path.join(site, "img", light)):
            light = dark
        shot["files"] = [(kind, name, png_size(os.path.join(site, "img", name)))
                         for kind, name in (("dark", dark), ("light", light))]
    if not any(shot.get("carousel", True) for shot in shots):
        raise ShotsError("shots.json has no picture for the carousel.")
    return shots


def picture(shot, indent):
    """The link around both themes' pictures."""
    pad = " " * indent
    lines = [f'{pad}<a class="shot-zoom" href="/img/{shot["files"][0][1]}">']
    for kind, name, (width, height) in shot["files"]:
        lines.append(f'{pad}  <img class="shot-{kind}" src="/img/{name}" alt="{html.escape(shot["alt"])}" '
                     f'width="{width}" height="{height}" loading="lazy">')
    lines += [f"{pad}  {HINT}", f"{pad}</a>"]
    return "\n".join(lines)


def carousel(shots):
    shots = [s for s in shots if s.get("carousel", True)]
    lines = ['', '  <nav class="shots-list" aria-label="Pictures of the window">']
    for shot in shots:
        lines.append(f'    <a href="#shot-{shot["id"]}">{html.escape(shot["tab"], quote=False)}</a>')
    lines += ["  </nav>", '  <div class="shots-track">']
    for shot in shots:
        lines += [
            f'    <figure class="shot" id="shot-{shot["id"]}">',
            picture(shot, 6),
            "      <figcaption>",
            f'        <h3>{html.escape(shot["title"], quote=False)}</h3>',
            f'        <p>{html.escape(shot["text"], quote=False)}</p>',
            "      </figcaption>",
            "    </figure>",
        ]
    lines += ["  </div>", "  "]
    return "\n".join(lines)


def apply(page, shots, name="The page"):
    """The page with its pictures filled in."""
    by_id = {shot["id"]: shot for shot in shots}

    def single(match):
        if match[2] not in by_id:
            raise ShotsError(f"{name} asks for the picture '{match[2]}', which is not in shots.json.")
        return f"{match[1]}\n{picture(by_id[match[2]], 4)}\n    {match[3]}"

    page = CAROUSEL.sub(lambda m: m[1] + carousel(shots) + m[2], page)
    return SINGLE.sub(single, page)


def pages(site):
    """Every HTML page of the site, sorted."""
    found = []
    for folder, _, names in os.walk(site):
        found += [os.path.join(folder, n) for n in names if n.endswith(".html")]
    return sorted(found)


def main(argv):
    args = argv[1:]
    check = "--check" in args
    args = [a for a in args if a != "--check"]
    if len(args) != 1:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    site = args[0]
    try:
        shots = load(site)
        changed = {}
        for path in pages(site):
            with open(path, encoding="utf-8") as f:
                old = f.read()
            new = apply(old, shots, os.path.relpath(path, site))
            if new != old:
                changed[path] = new
    except ShotsError as err:
        print(f"::warning::{err} The pictures on the site stay as they were.")
        return 1
    for path, new in changed.items():
        print(f"{'Out of date' if check else 'Updated'}: {os.path.relpath(path, site)}")
        if not check:
            with open(path, "w", encoding="utf-8") as f:
                f.write(new)
    if not changed:
        print("The pages match shots.json.")
    return 1 if check and changed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))

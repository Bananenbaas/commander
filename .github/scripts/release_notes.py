# SPDX-License-Identifier: GPL-2.0-or-later
"""Write the notes of a GitHub release.

Usage: python3 release_notes.py <tag> <CHANGELOG.md> <SHA256SUMS.txt> [<virustotal.md>]

The notes go to standard output: the bullets under "### Highlights" in the
changelog section of the tag's version, a link to the whole changelog at
that tag, which download is for whom, and, folded away, the SHA-256 of each
file with the VirusTotal links. virustotal.md is the list the release
workflow makes, one Markdown bullet per file; it may be missing or empty.

A version without a changelog section, or without highlights in it, ends
with exit code 1, so a release never goes out with empty notes.
"""

import re
import sys

REPO_URL = "https://github.com/Bananenbaas/commander"

TAG = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?")
SUM = re.compile(r"([0-9A-Fa-f]{64})[ \t]+\*?(\S.*)")

DOWNLOADS = """\
- Most users: the Setup.
- No install: the portable zip.
- Already running Commander: it updates itself.
- `commander-devicetest.exe`: the device test, to help add a device.
- `commander-writetest.exe`: the guided write test, for an Elgato Stream Deck XL.

The executables are not code-signed, so Windows SmartScreen may warn before the first start."""

CHECK = "Check a download: `Get-FileHash <file> -Algorithm SHA256` (PowerShell) or `sha256sum <file>`."


class NotesError(Exception):
    """The notes cannot be written; the message says why."""


def highlights(changelog, version):
    """The lines under '### Highlights' in the section of version."""
    head = f"## [{version}]"
    section = None
    for line in changelog.splitlines():
        if line.startswith("## "):
            if section is not None:
                break
            if line.startswith(head):
                section = []
        elif section is not None:
            section.append(line.rstrip())
    if section is None:
        raise NotesError(f"CHANGELOG.md has no section '{head}'.")
    lines = None
    for line in section:
        if line.startswith("### "):
            if lines is not None:
                break
            if line == "### Highlights":
                lines = []
        elif lines is not None and line:
            lines.append(line)
    if not lines:
        raise NotesError(
            f"The section '{head}' of CHANGELOG.md has no '### Highlights' with bullets; "
            "a release needs them for its notes.")
    return lines


def checksums(sums):
    """(name, sum) for each line of a SHA256SUMS.txt, in its order."""
    found = []
    for line in sums.splitlines():
        if not line.strip():
            continue
        match = SUM.fullmatch(line.strip())
        if not match:
            raise NotesError(f"Not a sha256sum line: {line!r}")
        found.append((match[2], match[1].lower()))
    if not found:
        raise NotesError("SHA256SUMS.txt lists no file.")
    return found


def notes(tag, changelog, sums, virustotal=""):
    """The whole text of the notes, ending in a newline."""
    if not TAG.fullmatch(tag):
        raise NotesError(f"'{tag}' is not a version tag such as v0.2.0 or v0.2.0-beta.1.")
    scans = [line.rstrip() for line in virustotal.splitlines() if line.strip()]
    out = ["## Highlights", ""]
    out += highlights(changelog, tag[1:])
    out += ["", f"Full details: [CHANGELOG]({REPO_URL}/blob/{tag}/CHANGELOG.md).", ""]
    out += ["## Downloads", "", DOWNLOADS, ""]
    out += ["<details>",
            "<summary>SHA-256 checksums and VirusTotal</summary>" if scans
            else "<summary>SHA-256 checksums</summary>",
            "", CHECK, "", "| File | SHA-256 |", "|---|---|"]
    out += [f"| `{name}` | `{digest}` |" for name, digest in checksums(sums)]
    if scans:
        out += ["", "VirusTotal scans of these exact files:", ""] + scans
    out += ["", "</details>"]
    return "\n".join(out) + "\n"


def main(argv):
    if len(argv) not in (4, 5):
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    try:
        with open(argv[2], encoding="utf-8") as f:
            changelog = f.read()
        with open(argv[3], encoding="utf-8") as f:
            sums = f.read()
        virustotal = ""
        if len(argv) == 5:
            try:
                with open(argv[4], encoding="utf-8") as f:
                    virustotal = f.read()
            except FileNotFoundError:
                pass
        text = notes(argv[1], changelog, sums, virustotal)
    except (OSError, NotesError) as err:
        print(f"::error::{err}", file=sys.stderr)
        return 1
    sys.stdout.buffer.write(text.encode("utf-8"))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))

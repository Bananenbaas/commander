# SPDX-License-Identifier: GPL-2.0-or-later
"""Point the download buttons of the project site at the newest release.

Usage: python3 release_links.py <releases.json> <page.html>...

releases.json is the answer of GET /repos/{owner}/{repo}/releases, newest
first, pre-releases included. Each page is changed in place: a link with
data-asset="<key>" right before its href gets the URL of the newest
release's matching file, and the text between <!-- release:begin --> and
<!-- release:end --> names that version. When the list is empty or cannot
be read, or a file is missing, the page keeps its links to the releases
page, so a failed lookup never breaks the site.
"""

import datetime
import html
import json
import re
import sys

REPO_URL = "https://github.com/Bananenbaas/commander"

ASSETS = {
    "setup": re.compile(r"Commander-Setup-[0-9A-Za-z.-]+\.exe"),
    "portable": re.compile(r"Commander-Portable-[0-9A-Za-z.-]+\.zip"),
    "devicetest": re.compile(r"commander-devicetest\.exe"),
}

TAG = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?")
LINK = re.compile(r'data-asset="([a-z]+)" href="[^"]*"')
LINE = re.compile(r"(<!-- release:begin -->).*?(<!-- release:end -->)", re.S)

# Spelled out so the date does not depend on the runner's locale.
MONTHS = ("January", "February", "March", "April", "May", "June", "July",
          "August", "September", "October", "November", "December")


def newest(releases):
    """The first published release with a version tag, or None."""
    for release in releases:
        if not isinstance(release, dict) or release.get("draft"):
            continue
        if TAG.fullmatch(release.get("tag_name") or ""):
            return release
    return None


def asset_links(release):
    """Map each key of ASSETS to the download URL of its file in release.

    Only URLs under this repository's download path for the release's own
    tag are taken, so the page never links anywhere else.
    """
    prefix = f"{REPO_URL}/releases/download/{release['tag_name']}/"
    found = {}
    for asset in release.get("assets") or []:
        name = asset.get("name") or ""
        url = asset.get("browser_download_url") or ""
        if url != prefix + name:
            continue
        for key, pattern in ASSETS.items():
            if pattern.fullmatch(name):
                found[key] = url
    return found


def version_line(release):
    """'Version 0.2.0-beta.1, December 2, 2026. Release notes, ...'"""
    tag = release["tag_name"]
    text = f"Version {html.escape(tag[1:])}"
    published = release.get("published_at")
    if published:
        when = datetime.datetime.fromisoformat(published.replace("Z", "+00:00"))
        text += f", {MONTHS[when.month - 1]} {when.day}, {when.year}"
    page = html.escape(f"{REPO_URL}/releases/tag/{tag}")
    return (f'{text}. <a href="{page}" rel="noopener noreferrer">'
            "Release notes, SHA-256 and VirusTotal</a>.")


def apply(page, releases):
    """Return the changed page and a list of warnings."""
    release = newest(releases)
    if release is None:
        return page, ["No published release found; the downloads link to the releases page."]
    found = asset_links(release)
    warnings = []

    def link(match):
        key = match[1]
        if key not in found:
            warning = f"{release['tag_name']} has no file for '{key}'; it links to the releases page."
            if warning not in warnings:
                warnings.append(warning)
            return match[0]
        return f'data-asset="{key}" href="{html.escape(found[key])}"'

    page = LINK.sub(link, page)
    page = LINE.sub(lambda m: m[1] + version_line(release) + m[2], page)
    return page, warnings


def main(argv):
    if len(argv) < 3:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    try:
        with open(argv[1], encoding="utf-8") as f:
            releases = json.load(f)
        if not isinstance(releases, list):
            raise ValueError("not a list")
    except (OSError, ValueError) as err:
        print(f"::warning::Could not read the releases ({err}); the downloads link to the releases page.")
        return 0
    seen = []
    for path in argv[2:]:
        with open(path, encoding="utf-8") as f:
            page = f.read()
        page, warnings = apply(page, releases)
        seen += [w for w in warnings if w not in seen]
        with open(path, "w", encoding="utf-8") as f:
            f.write(page)
    for warning in seen:
        print(f"::warning::{warning}")
    release = newest(releases)
    if release is not None:
        print(f"Downloads point at {release['tag_name']}.")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))

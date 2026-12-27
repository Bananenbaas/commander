# SPDX-License-Identifier: GPL-2.0-or-later
import importlib.util
import os
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(ROOT, ".github", "scripts", "release_links.py")
PAGE = os.path.join(ROOT, "site", "index.html")
DEVICE_PAGE = os.path.join(ROOT, "site", "add-your-device", "index.html")

spec = importlib.util.spec_from_file_location("release_links", SCRIPT)
release_links = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release_links)

DOWNLOAD = "https://github.com/Bananenbaas/commander/releases/download/"
RELEASES = "https://github.com/Bananenbaas/commander/releases"


def release(tag, names, draft=False, published="2026-12-02T22:26:17Z"):
    return {
        "tag_name": tag,
        "draft": draft,
        "prerelease": "-" in tag,
        "published_at": published,
        "assets": [{"name": n, "browser_download_url": DOWNLOAD + tag + "/" + n} for n in names],
    }


FILES = [
    "Commander-Setup-0.2.0-beta.1.exe",
    "Commander-Portable-0.2.0-beta.1.zip",
    "commander-devicetest.exe",
    "commander-windows-amd64.exe",
    "SHA256SUMS.txt",
]


class ReleaseLinksTest(unittest.TestCase):
    def setUp(self):
        with open(PAGE, encoding="utf-8") as f:
            self.page = f.read()
        with open(DEVICE_PAGE, encoding="utf-8") as f:
            self.page += f.read()  # the button for the device test is there

    def test_page_has_the_three_buttons_and_the_line(self):
        keys = [m[1] for m in release_links.LINK.finditer(self.page)]
        self.assertEqual(set(keys), set(release_links.ASSETS))
        self.assertEqual(len(release_links.LINE.findall(self.page)), 1)

    def test_newest_prerelease_is_linked(self):
        releases = [release("v0.2.0-beta.1", FILES), release("v0.1.0-beta.10", [])]
        page, warnings = release_links.apply(self.page, releases)
        self.assertEqual(warnings, [])
        tag = DOWNLOAD + "v0.2.0-beta.1/"
        self.assertIn(f'data-asset="setup" href="{tag}Commander-Setup-0.2.0-beta.1.exe"', page)
        self.assertIn(f'data-asset="portable" href="{tag}Commander-Portable-0.2.0-beta.1.zip"', page)
        self.assertIn(f'data-asset="devicetest" href="{tag}commander-devicetest.exe"', page)
        self.assertIn("Version 0.2.0-beta.1, December 2, 2026.", page)
        self.assertIn(RELEASES + "/tag/v0.2.0-beta.1", page)

    def test_drafts_and_odd_tags_are_skipped(self):
        releases = [
            release("v0.3.0-beta.1", FILES, draft=True),
            release("nightly", FILES),
            release("v0.2.0-beta.1", FILES),
        ]
        self.assertEqual(release_links.newest(releases)["tag_name"], "v0.2.0-beta.1")

    def test_missing_file_keeps_the_releases_page(self):
        page, warnings = release_links.apply(self.page, [release("v0.2.0-beta.1", FILES[1:])])
        self.assertIn(f'data-asset="setup" href="{RELEASES}"', page)
        self.assertEqual(len(warnings), 1)

    def test_url_outside_the_release_is_refused(self):
        bad = release("v0.2.0-beta.1", [])
        bad["assets"] = [{"name": "commander-devicetest.exe",
                          "browser_download_url": "https://example.com/commander-devicetest.exe"}]
        page, _ = release_links.apply(self.page, [bad])
        self.assertNotIn("example.com", page)
        self.assertIn(f'data-asset="devicetest" href="{RELEASES}"', page)

    def test_no_release_leaves_the_page(self):
        page, warnings = release_links.apply(self.page, [])
        self.assertEqual(page, self.page)
        self.assertEqual(len(warnings), 1)


if __name__ == "__main__":
    unittest.main()

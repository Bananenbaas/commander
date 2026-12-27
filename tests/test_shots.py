# SPDX-License-Identifier: GPL-2.0-or-later
import importlib.util
import json
import os
import shutil
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(ROOT, ".github", "scripts", "shots.py")
SITE = os.path.join(ROOT, "site")

spec = importlib.util.spec_from_file_location("shots", SCRIPT)
shots = importlib.util.module_from_spec(spec)
spec.loader.exec_module(shots)


class SiteTest(unittest.TestCase):
    def test_pages_match_the_list(self):
        """Fails when shots.json changed and shots.py was not run."""
        entries = shots.load(SITE)
        for path in shots.pages(SITE):
            with open(path, encoding="utf-8") as f:
                page = f.read()
            self.assertEqual(page, shots.apply(page, entries, path),
                             "run: python3 .github/scripts/shots.py site")

    def test_front_page_has_one_carousel(self):
        with open(os.path.join(SITE, "index.html"), encoding="utf-8") as f:
            self.assertEqual(len(shots.CAROUSEL.findall(f.read())), 1)


class ListTest(unittest.TestCase):
    def setUp(self):
        self.site = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.site)
        os.mkdir(os.path.join(self.site, "img"))
        self.png("window.png", 1200, 800)
        self.entry = {"id": "window", "picture": "window", "tab": "Window", "title": "A <window>",
                      "text": "What you see.", "alt": 'The "window".'}

    def png(self, name, width, height):
        with open(os.path.join(self.site, "img", name), "wb") as f:
            f.write(b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR" + width.to_bytes(4, "big") + height.to_bytes(4, "big"))

    def write(self, entries):
        with open(os.path.join(self.site, "shots.json"), "w", encoding="utf-8") as f:
            json.dump(entries, f)

    def test_size_and_text_come_from_the_file_and_the_list(self):
        self.write([self.entry])
        page = shots.apply("<!-- shots:begin -->old<!-- shots:end -->", shots.load(self.site))
        self.assertIn('width="1200" height="800"', page)
        self.assertIn("A &lt;window&gt;", page)
        self.assertIn('alt="The &quot;window&quot;."', page)
        self.assertNotIn("old", page)

    def test_light_picture_is_optional(self):
        self.write([self.entry])
        self.assertEqual([f[1] for f in shots.load(self.site)[0]["files"]], ["window.png", "window.png"])
        self.png("window-light.png", 1200, 800)
        self.assertEqual([f[1] for f in shots.load(self.site)[0]["files"]], ["window.png", "window-light.png"])

    def test_picture_outside_the_carousel(self):
        self.write([self.entry, {**self.entry, "id": "other", "tab": "Other", "carousel": False}])
        page = "<!-- shots:begin --><!-- shots:end --><!-- shot:other:begin --><!-- shot:other:end -->"
        page = shots.apply(page, shots.load(self.site))
        self.assertNotIn("#shot-other", page)
        self.assertEqual(page.count("shot-zoom"), 2)

    def test_filling_in_twice_changes_nothing(self):
        self.write([self.entry])
        entries = shots.load(self.site)
        once = shots.apply("<!-- shots:begin --><!-- shots:end --><!-- shot:window:begin --><!-- shot:window:end -->", entries)
        self.assertEqual(shots.apply(once, entries), once)

    def test_mistakes_are_named(self):
        cases = [
            ({**self.entry, "picture": "gone"}, "img/gone.png"),
            ({**self.entry, "alt": " "}, "'alt'"),
            ({**self.entry, "id": "Not Good"}, "'id'"),
            ({**self.entry, "picture": "../secret"}, "'picture'"),
            ({**self.entry, "titel": "x"}, "titel"),
        ]
        for entry, part in cases:
            self.write([entry])
            with self.assertRaises(shots.ShotsError) as caught:
                shots.load(self.site)
            self.assertIn(part, str(caught.exception))
        self.write([self.entry, self.entry])
        with self.assertRaises(shots.ShotsError):
            shots.load(self.site)

    def test_page_with_an_unknown_picture(self):
        self.write([self.entry])
        with self.assertRaises(shots.ShotsError):
            shots.apply("<!-- shot:gone:begin --><!-- shot:gone:end -->", shots.load(self.site))


if __name__ == "__main__":
    unittest.main()

# SPDX-License-Identifier: GPL-2.0-or-later
import importlib.util
import os
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(ROOT, ".github", "scripts", "umami_tag.py")
PAGE = os.path.join(ROOT, "site", "index.html")
PAGES = [PAGE] + [os.path.join(ROOT, "site", name, "index.html")
                  for name in ("devices", "add-your-device", "privacy")]

spec = importlib.util.spec_from_file_location("umami_tag", SCRIPT)
umami_tag = importlib.util.module_from_spec(spec)
spec.loader.exec_module(umami_tag)

URL = "https://api.commander.work/umami/script.js"
ID = "6e16b0fa-930e-4a75-bd80-66bf3a5bdc43"


def csp(page):
    return umami_tag.CSP.search(page)[2]


class UmamiTagTest(unittest.TestCase):
    def setUp(self):
        with open(PAGE, encoding="utf-8") as f:
            self.page = f.read()

    def test_page_has_one_csp_head_and_note(self):
        for path in PAGES:
            with open(path, encoding="utf-8") as f:
                page = f.read()
            self.assertEqual(len(umami_tag.CSP.findall(page)), 1, path)
            self.assertEqual(page.count("</head>"), 1, path)
            self.assertEqual(len(umami_tag.NOTE.findall(page)), 1, path)
            self.assertNotIn("connect-src", csp(page), path)

    def test_no_script_url_leaves_the_page(self):
        for url in ("", "  ", None):
            page, warnings = umami_tag.apply(self.page, url, ID)
            self.assertEqual(page, self.page)
            self.assertEqual(warnings, [])

    def test_script_and_policy_are_added(self):
        page, warnings = umami_tag.apply(self.page, URL, ID)
        self.assertEqual(warnings, [])
        self.assertIn(
            f'<script defer src="/stats.js" data-src="{URL}" data-website-id="{ID}" data-domains="commander.work">'
            "</script>\n</head>", page)
        policy = csp(page)
        self.assertIn("script-src 'self' https://api.commander.work", policy)
        self.assertIn("connect-src https://api.commander.work", policy)
        self.assertIn("default-src 'none'", policy)
        self.assertIn("data-statistics", page)
        # The counter itself is never in the page: stats.js asks first.
        self.assertNotIn(f' src="{URL}"', page)
        self.assertNotIn("data-host-url", page)

    def test_host_url_sets_the_attribute_and_connect_src(self):
        page, warnings = umami_tag.apply(self.page, URL, ID, "https://collect.example.org/umami")
        self.assertEqual(warnings, [])
        self.assertIn('data-host-url="https://collect.example.org/umami"', page)
        self.assertIn("connect-src https://collect.example.org", csp(page))
        self.assertIn("script-src 'self' https://api.commander.work", csp(page))

    def test_bad_values_leave_the_page(self):
        cases = [
            ("http://api.commander.work/script.js", ID, ""),
            ("https://api.commander.work/x.js\" onload=\"alert(1)", ID, ""),
            ("javascript:alert(1)", ID, ""),
            (URL, "not-an-id", ""),
            (URL, ID, "http://api.commander.work"),
        ]
        for url, website, host in cases:
            page, warnings = umami_tag.apply(self.page, url, website, host)
            self.assertEqual(page, self.page, url)
            self.assertEqual(len(warnings), 1, url)

    def test_runs_after_the_release_links(self):
        with open(os.path.join(ROOT, ".github", "workflows", "pages.yml"), encoding="utf-8") as f:
            workflow = f.read()
        self.assertLess(workflow.index("python3 .github/scripts/release_links.py"), workflow.index("python3 .github/scripts/umami_tag.py"))


if __name__ == "__main__":
    unittest.main()

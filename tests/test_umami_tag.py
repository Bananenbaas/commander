# SPDX-License-Identifier: GPL-2.0-or-later
import importlib.util
import os
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(ROOT, ".github", "scripts", "umami_tag.py")
PAGE = os.path.join(ROOT, "site", "index.html")

spec = importlib.util.spec_from_file_location("umami_tag", SCRIPT)
umami_tag = importlib.util.module_from_spec(spec)
spec.loader.exec_module(umami_tag)

URL = "https://api.mairel.solutions/umami/script.js"
ID = "6e16b0fa-930e-4a75-bd80-66bf3a5bdc43"


def csp(page):
    return umami_tag.CSP.search(page)[2]


class UmamiTagTest(unittest.TestCase):
    def setUp(self):
        with open(PAGE, encoding="utf-8") as f:
            self.page = f.read()

    def test_page_has_one_csp_head_and_note(self):
        self.assertEqual(len(umami_tag.CSP.findall(self.page)), 1)
        self.assertEqual(self.page.count("</head>"), 1)
        self.assertEqual(len(umami_tag.NOTE.findall(self.page)), 1)
        self.assertNotIn("connect-src", csp(self.page))

    def test_no_script_url_leaves_the_page(self):
        for url in ("", "  ", None):
            page, warnings = umami_tag.apply(self.page, url, ID)
            self.assertEqual(page, self.page)
            self.assertEqual(warnings, [])

    def test_script_and_policy_are_added(self):
        page, warnings = umami_tag.apply(self.page, URL, ID)
        self.assertEqual(warnings, [])
        self.assertIn(
            f'<script defer src="{URL}" data-website-id="{ID}" data-domains="commander.work" '
            'data-exclude-search="true" data-exclude-hash="true" data-do-not-track="true">'
            "</script>\n</head>", page)
        policy = csp(page)
        self.assertIn("script-src 'self' https://api.mairel.solutions", policy)
        self.assertIn("connect-src https://api.mairel.solutions", policy)
        self.assertIn("default-src 'none'", policy)
        self.assertIn("counts visits", page)
        self.assertNotIn("data-host-url", page)

    def test_host_url_sets_the_attribute_and_connect_src(self):
        page, warnings = umami_tag.apply(self.page, URL, ID, "https://collect.example.org/umami")
        self.assertEqual(warnings, [])
        self.assertIn('data-host-url="https://collect.example.org/umami"', page)
        self.assertIn("connect-src https://collect.example.org", csp(page))
        self.assertIn("script-src 'self' https://api.mairel.solutions", csp(page))

    def test_bad_values_leave_the_page(self):
        cases = [
            ("http://api.mairel.solutions/script.js", ID, ""),
            ("https://api.mairel.solutions/x.js\" onload=\"alert(1)", ID, ""),
            ("javascript:alert(1)", ID, ""),
            (URL, "not-an-id", ""),
            (URL, ID, "http://api.mairel.solutions"),
        ]
        for url, website, host in cases:
            page, warnings = umami_tag.apply(self.page, url, website, host)
            self.assertEqual(page, self.page, url)
            self.assertEqual(len(warnings), 1, url)

    def test_runs_after_the_release_links(self):
        with open(os.path.join(ROOT, ".github", "workflows", "pages.yml"), encoding="utf-8") as f:
            workflow = f.read()
        self.assertLess(workflow.index("release_links.py \""), workflow.index("umami_tag.py \""))


if __name__ == "__main__":
    unittest.main()

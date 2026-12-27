# SPDX-License-Identifier: GPL-2.0-or-later
"""Add the Umami visit counter to the project site, when it is configured.

Usage: python3 umami_tag.py <page.html>...

Reads UMAMI_SCRIPT_URL, UMAMI_WEBSITE_ID and the optional UMAMI_HOST_URL
from the environment (repository variables in the Pages workflow).
Each page is changed in place:

- a <script> tag for the site's own stats.js goes right before </head>, with
  the counter's address and website ID. stats.js asks the visitor first and
  loads the counter only after a yes;
- the page's Content-Security-Policy allows the counter's origin in
  script-src, and the origin it sends visits to in connect-src;
- between <!-- analytics:begin --> and <!-- analytics:end --> in the footer
  comes a button that opens the question again.

What is stored is described in site/privacy/index.html: change that page
along with anything here or in stats.js that changes it.

When UMAMI_SCRIPT_URL is empty the page is left exactly as it is. When a
value is not valid the page is left as it is too, with a warning, so a
wrong setting never breaks the site.
"""

import html
import os
import re
import sys
import urllib.parse

DOMAIN = "commander.work"

UUID = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
CSP = re.compile(r'(<meta http-equiv="Content-Security-Policy" content=")([^"]*)(">)')
NOTE = re.compile(r"(<!-- analytics:begin -->).*?(<!-- analytics:end -->)", re.S)

FOOTER = '<button type="button" class="link-btn" data-statistics hidden>Visit statistics</button>'


def origin(url):
    """The origin of an https URL with a host, or None."""
    try:
        parts = urllib.parse.urlsplit(url)
    except ValueError:
        return None
    if parts.scheme != "https" or not parts.hostname or parts.username or parts.password:
        return None
    if any(c in url for c in "\"'<> \t\r\n;,"):
        return None
    return f"https://{parts.netloc}"


def add_source(policy, directive, source):
    """Add source to directive in a CSP; create the directive when missing."""
    parts = [p.strip() for p in policy.split(";") if p.strip()]
    for i, part in enumerate(parts):
        words = part.split()
        if words[0] == directive:
            if source not in words[1:]:
                words = [w for w in words if w != "'none'"] + [source]
            parts[i] = " ".join(words)
            break
    else:
        parts.append(f"{directive} {source}")
    return "; ".join(parts)


def apply(page, script_url, website_id, host_url=""):
    """Return the changed page and a list of warnings."""
    script_url = (script_url or "").strip()
    website_id = (website_id or "").strip().lower()
    host_url = (host_url or "").strip()
    if not script_url:
        return page, []
    script_origin = origin(script_url)
    if script_origin is None:
        return page, ["UMAMI_SCRIPT_URL is not an https URL; the site counts no visits."]
    if not UUID.fullmatch(website_id):
        return page, ["UMAMI_WEBSITE_ID is not a website ID; the site counts no visits."]
    send_origin = script_origin
    if host_url:
        send_origin = origin(host_url)
        if send_origin is None:
            return page, ["UMAMI_HOST_URL is not an https URL; the site counts no visits."]
    if len(CSP.findall(page)) != 1 or page.count("</head>") != 1 or len(NOTE.findall(page)) != 1:
        return page, ["The page has no single CSP, </head> or analytics note; the site counts no visits."]

    attrs = [
        f'data-src="{html.escape(script_url)}"',
        f'data-website-id="{website_id}"',
        f'data-domains="{DOMAIN}"',
    ]
    if host_url:
        attrs.append(f'data-host-url="{html.escape(host_url)}"')
    tag = f'<script defer src="/stats.js" {" ".join(attrs)}></script>\n'

    def csp(match):
        policy = add_source(match[2], "script-src", script_origin)
        policy = add_source(policy, "connect-src", send_origin)
        return match[1] + policy + match[3]

    page = CSP.sub(csp, page)
    page = page.replace("</head>", tag + "</head>")
    page = NOTE.sub(lambda m: m[1] + FOOTER + m[2], page)
    return page, []


def main(argv):
    if len(argv) < 2:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    seen = []
    for path in argv[1:]:
        with open(path, encoding="utf-8") as f:
            page = f.read()
        page, warnings = apply(page, os.environ.get("UMAMI_SCRIPT_URL"),
                               os.environ.get("UMAMI_WEBSITE_ID"), os.environ.get("UMAMI_HOST_URL"))
        seen += [f"{path}: {warning}" for warning in warnings]
        with open(path, "w", encoding="utf-8") as f:
            f.write(page)
    for warning in seen:
        print(f"::warning::{warning}")
    if not (os.environ.get("UMAMI_SCRIPT_URL") or "").strip():
        print("UMAMI_SCRIPT_URL is not set; the site counts no visits.")
    elif not seen:
        print("The site counts visits with Umami, after a yes.")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))

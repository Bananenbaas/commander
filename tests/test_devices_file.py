# SPDX-License-Identifier: GPL-2.0-or-later
import contextlib
import email.message
import hashlib
import importlib.util
import io
import json
import os
import re
import struct
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.request
import urllib.response
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / ".github" / "scripts" / "devices_file.py"
NAMES = ROOT / "screen" / "internal" / "update" / "testdata" / "second-file-names.json"

spec = importlib.util.spec_from_file_location("devices_file", SCRIPT)
devices_file = importlib.util.module_from_spec(spec)
spec.loader.exec_module(devices_file)
Problem = devices_file.Problem

LIST = "https://api.github.com/repos/Bananenbaas/commander/releases?per_page=100&page="
FILES = "https://github.com/Bananenbaas/commander/releases/download/"
BOT = "github-actions[bot]"
OLD = "commander-devices-0.5.0.exe"
DATA = b"MZ the program of 0.5.0"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def sums_with(*files):
    lines = [f"{'a' * 64}  commander-windows-amd64.exe", *(f"{digest(data)}  {name}" for name, data in files)]
    return ("\n".join(lines) + "\n").encode()


def release(tag, *names, draft=False, published="2026-12-31T12:00:00Z", who=BOT):
    assets = [{"name": name, "uploader": {"login": who}, "browser_download_url": "https://example.com/" + name}
              for name in ("commander-windows-amd64.exe", *names, "SHA256SUMS.txt")]
    return {"tag_name": tag, "draft": draft, "published_at": published, "assets": assets}


class Pretend(urllib.request.HTTPSHandler):
    def __init__(self, answers):
        super().__init__()
        self.answers = answers
        self.asked = []

    def https_open(self, req):
        self.asked.append((req.full_url, req.get_header("Authorization")))
        answer = self.answers.get(req.full_url, (404, {}, b""))
        if isinstance(answer, Exception):
            raise answer
        code, fields, body = answer if isinstance(answer, tuple) else (200, {}, answer)
        headers = email.message.Message()
        for name, value in fields.items():
            headers[name] = value
        response = urllib.response.addinfourl(io.BytesIO(body), headers, req.full_url, code)
        response.msg = "pretend"
        return response


def github(releases, files=None, token="secret"):
    answers = {LIST + "1": json.dumps(releases).encode()}
    answers.update({FILES + path: body for path, body in (files or {}).items()})
    pretend = Pretend(answers)
    return devices_file.GitHub(token, (pretend,)), pretend


class NamesTest(unittest.TestCase):
    def test_the_names_that_commander_takes(self):
        names = json.loads(NAMES.read_text(encoding="utf-8"))
        self.assertGreater(len(names), 30)
        for one in names:
            with self.subTest(one):
                self.assertEqual(devices_file.is_file_of(one["file"], one["release"]), one["ok"])

    def test_the_order_of_versions(self):
        versions = ["0.4.9", "0.5.0-1", "0.5.0-2", "0.5.0-10", "0.5.0-beta", "0.5.0-beta.2", "0.5.0-beta.10",
                    "0.5.0-beta.x", "0.5.0-rc.1", "0.5.0", "0.5.1-beta.1", "0.10.0", "1.0.0"]
        orders = [devices_file.order_of(version) for version in versions]
        self.assertEqual(sorted(orders), orders)
        self.assertEqual(len(set(orders)), len(orders))

    def test_a_tag_that_gives_no_name(self):
        self.assertEqual(devices_file.new_name("v0.5.0-beta.3"), "commander-devices-0.5.0-beta.3.exe")
        for tag in ("v0.5.0-Beta.3", "v0.5", "0.5.0", "v0.5.0-" + "a" * 60, "v0.5.0/../x", ""):
            with self.subTest(tag), self.assertRaises(Problem):
                devices_file.new_name(tag)

    def test_the_folder_has_one_file(self):
        for names, tag, good in (
            ([OLD, "commander-windows-amd64.exe"], "v0.5.0", True),
            ([OLD], "v0.6.0", True),
            ([], "v0.5.0", False),
            ([OLD, "commander-devices-0.4.0.exe"], "v0.5.0", False),
            ([OLD], "v0.4.0", False),
            (["Commander-Devices-0.5.0.exe"], "v0.5.0", False),
        ):
            with self.subTest(names, tag=tag), tempfile.TemporaryDirectory() as folder:
                for name in names:
                    (Path(folder) / name).write_bytes(DATA)
                if good:
                    self.assertEqual(devices_file.the_file(folder, tag).name, OLD)
                else:
                    with self.assertRaises(Problem):
                        devices_file.the_file(folder, tag)


class LastReleaseTest(unittest.TestCase):
    def last(self, releases, tag="v0.6.0"):
        found = devices_file.last_with_file(releases, tag)
        return found and (found[0]["tag_name"], found[1])

    def test_the_highest_below_the_tag(self):
        releases = [
            release("v0.5.0-beta.2", "commander-devices-0.5.0-beta.2.exe"),
            release("v0.5.0-beta.10", "commander-devices-0.5.0-beta.2.exe"),
            release("v0.6.0", "commander-devices-0.6.0.exe"),
            release("v0.7.0", "commander-devices-0.7.0.exe"),
        ]
        self.assertEqual(self.last(releases), ("v0.5.0-beta.10", "commander-devices-0.5.0-beta.2.exe"))
        self.assertEqual(self.last(releases, ""), ("v0.7.0", "commander-devices-0.7.0.exe"))

    def test_releases_that_do_not_count(self):
        good = release("v0.4.0", "commander-devices-0.4.0.exe")
        for bad in (
            release("v0.5.0"),
            release("v0.5.0", OLD, draft=True),
            release("v0.5.0", OLD, published=None),
            release("v0.5.0", OLD, "commander-devices-0.4.0.exe"),
            release("v0.5.0", "commander-devices-0.5.1.exe"),
            release("v0.5.0", "Commander-Devices-0.5.0.exe"),
            release("nightly", OLD),
        ):
            with self.subTest(bad["tag_name"]):
                self.assertEqual(self.last([bad, good]), ("v0.4.0", "commander-devices-0.4.0.exe"))
                self.assertIsNone(self.last([bad]))

    def test_a_long_list_comes_in_pages(self):
        first = [release(f"v0.1.{i}") for i in range(100)]
        api, pretend = github(first)
        pretend.answers[LIST + "2"] = json.dumps([release("v0.5.0", OLD)]).encode()
        self.assertEqual(self.last(api.releases()), ("v0.5.0", OLD))
        self.assertEqual([address for address, _ in pretend.asked], [LIST + "1", LIST + "2"])

    def test_no_list_is_an_error(self):
        for answer in ((500, {}, b""), (403, {}, b"{}"), b"{}", b"<html>", b"", OSError("no route"),
                       (302, {"Location": "https://github.com/x"}, b"")):
            with self.subTest(answer), self.assertRaises(Problem):
                api, pretend = github([])
                pretend.answers[LIST + "1"] = answer
                api.releases()


class TemporaryRepository:
    def __init__(self, folder):
        self.root = Path(folder)
        self.git("init", "-q")
        for name in ("Cargo.toml", "Cargo.lock", "rust-toolchain.toml", ".cargo/config.toml",
                     ".github/scripts/devices_file.py", "crates/devices/src/main.rs", "crates/devices/tests/a.rs",
                     "crates/family-razer/models/a.toml", "crates/tester/src/main.rs", "screen/main.go"):
            self.write(name, "one")
        self.commit()
        self.git("tag", "v0.5.0")

    def git(self, *args):
        subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.com", *args],
                       cwd=self.root, check=True, capture_output=True)

    def write(self, name, text):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def commit(self):
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", "a change")


class UnchangedTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        self.addCleanup(folder.cleanup)
        clean = {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}
        patch = mock.patch.dict(os.environ, clean)
        patch.start()
        self.addCleanup(patch.stop)
        self.repository = TemporaryRepository(folder.name)

    def is_unchanged(self, version="0.5.0"):
        return devices_file.is_unchanged_since(self.repository.root, version)

    def test_what_makes_a_new_file(self):
        self.assertTrue(self.is_unchanged())
        for name in ("Cargo.toml", "Cargo.lock", "rust-toolchain.toml", ".cargo/config.toml",
                     ".github/scripts/devices_file.py", "crates/devices/src/main.rs", "crates/new/src/lib.rs",
                     "crates/family-razer/models/a.toml", "crates/family-razer/models/new.toml",
                     "crates/devices/src/tests/a.rs", "crates/devices/build.rs", "crates/testers/src/a.rs"):
            with self.subTest(name):
                self.repository.git("checkout", "-q", "v0.5.0")
                self.repository.write(name, "two")
                self.repository.commit()
                self.assertFalse(self.is_unchanged())

    def test_what_does_not(self):
        for name in ("screen/main.go", "docs/a.md", "crates/devices/tests/a.rs", "crates/hid/examples/list.rs",
                     "crates/hid/fixtures/a.toml", "crates/wire/cases/good.jsonl", "crates/tester/src/main.rs",
                     "crates/sim/src/lib.rs", "crates/standards/src/lib.rs"):
            self.repository.write(name, "two")
        self.repository.commit()
        self.assertTrue(self.is_unchanged())

    def test_a_file_that_is_gone_makes_a_new_one(self):
        (self.repository.root / "Cargo.lock").unlink()
        self.repository.commit()
        self.assertFalse(self.is_unchanged())

    def test_no_such_tag_makes_a_new_one(self):
        self.assertFalse(self.is_unchanged("0.4.0"))

    def test_a_git_that_fails_is_an_error(self):
        with tempfile.TemporaryDirectory() as empty, self.assertRaises(Problem):
            devices_file.is_unchanged_since(empty, "0.5.0")

    def find(self, releases, files, tag="v0.6.0"):
        api, self.pretend = github(releases, files)
        folder = self.repository.root / "out"
        unchanged, why = devices_file.find(api, self.repository.root, tag, folder)
        return unchanged, why, {path.name: path.read_bytes() for path in folder.glob("*")}

    def good_files(self, tag="v0.5.0"):
        return {f"{tag}/{OLD}": DATA, f"{tag}/SHA256SUMS.txt": sums_with((OLD, DATA))}

    def test_an_unchanged_file_ships_again(self):
        unchanged, why, files = self.find([release("v0.5.0", OLD)], self.good_files())
        self.assertTrue(unchanged)
        self.assertIn("unchanged since v0.5.0", why)
        self.assertEqual(files, {OLD: DATA})
        self.assertEqual(self.pretend.asked, [
            (LIST + "1", "Bearer secret"),
            (FILES + "v0.5.0/SHA256SUMS.txt", None),
            (FILES + "v0.5.0/" + OLD, None),
        ])

    def test_it_comes_from_the_last_release_that_had_it(self):
        self.repository.commit()
        self.repository.git("tag", "v0.5.1")
        releases = [release("v0.5.1", OLD), release("v0.5.0", OLD)]
        unchanged, why, files = self.find(releases, self.good_files("v0.5.1"))
        self.assertTrue(unchanged)
        self.assertIn("since v0.5.0", why)
        self.assertEqual(files, {OLD: DATA})

    def test_a_change_after_the_file_was_made_counts_also_when_a_later_release_had_it(self):
        self.repository.write("Cargo.lock", "two")
        self.repository.commit()
        self.repository.git("tag", "v0.5.1")
        self.assertEqual(self.find([release("v0.5.1", OLD)], {})[::2], (False, {}))

    def test_a_new_file_asks_for_no_old_one(self):
        self.assertEqual(self.find([release("v0.4.0")], {})[::2], (False, {}))
        self.repository.write("Cargo.lock", "two")
        self.repository.commit()
        self.assertEqual(self.find([release("v0.5.0", OLD)], {})[::2], (False, {}))
        self.assertEqual(len(self.pretend.asked), 1)

    def test_an_old_file_that_is_not_right_is_an_error(self):
        good, name, sums = self.good_files(), f"v0.5.0/{OLD}", "v0.5.0/SHA256SUMS.txt"
        elsewhere = {"Location": "https://example.com/" + OLD}
        for what, one, files in (
            ("uploaded by hand", release("v0.5.0", OLD, who="Bananenbaas"), good),
            ("another file", release("v0.5.0", OLD), {**good, name: b"MZ another"}),
            ("another sum", release("v0.5.0", OLD), {**good, sums: sums_with((OLD, b"x"))}),
            ("no sum", release("v0.5.0", OLD), {**good, sums: sums_with()}),
            ("two sums", release("v0.5.0", OLD), {**good, sums: sums_with((OLD, DATA), (OLD, DATA))}),
            ("gone", release("v0.5.0", OLD), {sums: good[sums]}),
            ("no list of sums", release("v0.5.0", OLD), {name: DATA}),
            ("half of it", release("v0.5.0", OLD), {**good, name: (200, {"Content-Length": "99"}, DATA)}),
            ("sent elsewhere", release("v0.5.0", OLD), {**good, name: (302, elsewhere, b"")}),
            ("sent to http", release("v0.5.0", OLD), {**good, name: (302, {"Location": "http://github.com/x"}, b"")}),
        ):
            with self.subTest(what):
                with self.assertRaises(Problem):
                    self.find([one], files)
                self.assertFalse((self.repository.root / "out" / OLD).exists())
                self.assertFalse([address for address, _ in self.pretend.asked if "example.com" in address])

    def test_one_uploaded_sum_by_hand_is_an_error(self):
        one = release("v0.5.0", OLD)
        one["assets"][-1]["uploader"]["login"] = "Bananenbaas"
        with self.assertRaises(Problem):
            self.find([one], self.good_files())

    def test_a_file_that_is_too_large_is_an_error(self):
        with mock.patch.object(devices_file, "MAX_FILE", len(DATA) - 1), self.assertRaises(Problem):
            self.find([release("v0.5.0", OLD)], self.good_files())

    def test_the_way_github_sends_a_download(self):
        there = "https://release-assets.githubusercontent.com/x"
        files = {**self.good_files(), f"v0.5.0/{OLD}": (302, {"Location": there}, b"")}
        api, pretend = github([release("v0.5.0", OLD)], files)
        pretend.answers[there] = DATA
        folder = self.repository.root / "out"
        self.assertTrue(devices_file.find(api, self.repository.root, "v0.6.0", folder)[0])
        self.assertEqual(pretend.asked[-1], (there, None))

    def test_four_redirects_are_too_many(self):
        api, pretend = github([])
        for i in range(5):
            pretend.answers[f"https://github.com/{i}"] = (302, {"Location": f"https://github.com/{i + 1}"}, b"")
        pretend.answers["https://github.com/3"] = b"three"
        get = lambda: api.get("https://github.com/0", 10, devices_file.is_file_address, {})
        self.assertEqual(get(), b"three")
        pretend.answers["https://github.com/3"] = (302, {"Location": "https://github.com/4"}, b"")
        pretend.answers["https://github.com/4"] = b"four"
        with self.assertRaises(Problem):
            get()


class AddressTest(unittest.TestCase):
    def test_addresses(self):
        for address, is_good in (
            ("https://github.com/x", True),
            ("https://github.com:443/x", True),
            ("https://objects.githubusercontent.com/x", True),
            ("http://github.com/x", False),
            ("https://github.com:8443/x", False),
            ("https://github.com:x/x", False),
            ("https://github.com@example.com/x", False),
            ("https://github.com.example.com/x", False),
            ("https://githubusercontent.com.example.com/x", False),
            ("https://evilgithubusercontent.com/x", False),
            ("file:///c:/x", False),
        ):
            with self.subTest(address):
                self.assertEqual(devices_file.is_file_address(address), is_good)
        self.assertTrue(devices_file.is_list_address("https://api.github.com/x"))
        self.assertFalse(devices_file.is_list_address("https://github.com/x"))


MANIFEST = b"""\xef\xbb\xbf<?xml version='1.0' encoding='UTF-8' standalone='yes'?>
<assembly xmlns='urn:schemas-microsoft-com:asm.v1' manifestVersion='1.0'>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level='asInvoker' uiAccess='false' />
      </requestedPrivileges>
    </security>
  </trustInfo>
</assembly>
"""


def resources(at, *found):
    def table(entries):
        head = struct.pack("<IIHHHH", 0, 0, 0, 0, 0, len(entries))
        return head + b"".join(struct.pack("<II", *entry) for entry in entries)

    down = 1 << 31
    data = table([(kind, down | 16 + 8 * len(found) + 88 * i) for i, (kind, *_) in enumerate(found)])
    ends = len(data) + 88 * len(found)
    content = b""
    for i, (_, number, text) in enumerate(found):
        here = len(data)
        data += table([(number, down | here + 24)]) + table([(1033, here + 48)])
        data += struct.pack("<IIII", at + ends + len(content), len(text), 0, 0) + bytes(24)
        content += text
    return data + content


def program(*libraries, machine=0x8664, later=0, has=((24, 1, MANIFEST),)):
    header, start, raw = 0x80, 0x1000, 0x400
    names, table = b"", b""
    at = start + 20 * (len(libraries) + 1)
    for library in libraries:
        table += struct.pack("<IIIII", 0, 0, 0, at + len(names), 0)
        names += library.encode() + b"\0"
    body = table + bytes(20) + names
    directories = bytearray(16 * 8)
    if has:
        struct.pack_into("<I", directories, 2 * 8, start + len(body))
        body += resources(start + len(body), *has)
    struct.pack_into("<I", directories, 8, start)
    struct.pack_into("<I", directories, 13 * 8, later)
    data = bytearray(raw)
    data[:2] = b"MZ"
    struct.pack_into("<I", data, 0x3c, header)
    data[header:header + 4] = b"PE\0\0"
    struct.pack_into("<HHIIIHH", data, header + 4, machine, 1, 0, 0, 0, 240, 0)
    struct.pack_into("<H", data, header + 24, 0x20b)
    data[header + 24 + 112:header + 24 + 240] = directories
    struct.pack_into("<8sIIII", data, header + 24 + 240, b".idata", len(body), start, len(body), raw)
    return bytes(data) + body


class CheckTest(unittest.TestCase):
    def check(self, data):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / OLD
            path.write_bytes(data)
            return devices_file.check(path)

    def test_a_good_file(self):
        said = self.check(
            program("KERNEL32.dll", "ntdll.dll", "bcryptPrimitives.dll", "api-ms-win-core-synch-l1-2-0.dll", "ADVAPI32.dll")
        )
        self.assertIn("needs kernel32.dll, ntdll.dll, bcryptprimitives.dll, api-ms-win-core-synch-l1-2-0.dll, advapi32.dll", said)

    def test_files_that_may_not_ship(self):
        good = program("kernel32.dll")
        for what, data in (
            ("the C library of Visual Studio", program("kernel32.dll", "VCRUNTIME140.dll")),
            ("a library for the network", program("ws2_32.dll", "kernel32.dll")),
            ("a library of a device", program("kernel32.dll", "hid.dll")),
            ("a library that comes later", program("kernel32.dll", later=0x1000)),
            ("no library", program()),
            ("another processor", program("kernel32.dll", machine=0x14c)),
            ("nothing", b""),
            ("no program", b"#!/bin/sh\n"),
            ("half a program", good[:0x90]),
            ("a program without its end", good[:-3]),
        ):
            with self.subTest(what), self.assertRaises(Problem):
                self.check(data)

    def test_a_library_that_windows_does_not_know(self):
        for name in ("api-ms-win-evil-synch-l1-2-0.dll", "api-ms-win-core-synch-l1-2-9.dll", "api-ms-win-crt-heap-l1-1-0.dll"):
            with self.subTest(name), self.assertRaisesRegex(Problem, name):
                self.check(program("kernel32.dll", name))

    def test_a_manifest_that_windows_would_not_keep_to(self):
        def changed(old, new):
            self.assertIn(old, MANIFEST)
            return [(24, 1, MANIFEST.replace(old, new))]

        for what, has in (
            ("no resources", []),
            ("only an icon", [(3, 1, b"icon")]),
            ("the number of a library", [(24, 2, MANIFEST)]),
            ("nothing in it", [(24, 1, b" ")]),
            ("no XML", [(24, 1, b"manifest")]),
            ("a library of the folder", changed(b"</assembly>", b"<file name='kernel32.dll'/></assembly>")),
            ("an assembly of the folder", changed(b"</assembly>", b"<dependency/></assembly>")),
            ("the rights of an administrator", changed(b"asInvoker", b"requireAdministrator")),
            ("the keys of other programs", changed(b"uiAccess='false'", b"uiAccess='true'")),
        ):
            with self.subTest(what), self.assertRaisesRegex(Problem, "manifest"):
                self.check(program("kernel32.dll", has=has))
        self.check(program("kernel32.dll", has=[(3, 1, b"icon"), (24, 1, MANIFEST)]))

    def test_the_largest_file(self):
        good = program("kernel32.dll")
        with mock.patch.object(devices_file, "MAX_FILE", len(good)):
            self.check(good)
        with mock.patch.object(devices_file, "MAX_FILE", len(good) - 1), self.assertRaises(Problem):
            self.check(good)

    def test_the_same_limit_as_commander(self):
        source = (ROOT / "screen" / "internal" / "update" / "second.go").read_text(encoding="utf-8")
        self.assertIn("MaxSecondSize = 16 << 20\n", source)
        self.assertIn("maxSecondVersion = 64\n", source)
        self.assertEqual((devices_file.MAX_FILE, devices_file.MAX_VERSION), (16 << 20, 64))


HELLO = """
import json, sys
hello = json.loads(sys.stdin.readline())
assert hello["call"] == "hello"
print(json.dumps({"id": hello["id"], "result": {"protocol": 1, "version": "0.5.0", "families": []}}), flush=True)
"""
STOP = """
stop = json.loads(sys.stdin.readline())
assert stop["call"] == "stop"
print(json.dumps({"id": stop["id"], "result": {}}), flush=True)
"""


class HelloTest(unittest.TestCase):
    def hello(self, source, version="0.5.0", protocol=1):
        return devices_file.say_hello([sys.executable, "-c", source], version, protocol)

    def test_it_says_its_version(self):
        self.assertIn("0.5.0", self.hello(HELLO + STOP))

    def test_what_is_wrong(self):
        for what, source, version, protocol in (
            ("another version", HELLO + STOP, "0.6.0", 1),
            ("another protocol", HELLO + STOP, "0.5.0", 2),
            ("an error", "print('{\"id\":1,\"error\":{\"code\":\"protocol\"}}')", "0.5.0", 1),
            ("nothing", "", "0.5.0", 1),
            ("no JSON", "print('hello')", "0.5.0", 1),
            ("a bad end", HELLO + STOP + "sys.exit(1)", "0.5.0", 1),
        ):
            with self.subTest(what), self.assertRaises(Problem):
                self.hello(source, version, protocol)

    def test_it_hangs(self):
        forever = "\nimport time\ntime.sleep(60)\n"
        began = time.monotonic()
        with mock.patch.object(devices_file, "HELLO_SECONDS", 1), self.assertRaises(Problem):
            self.hello(forever)
        with mock.patch.object(devices_file, "STOP_SECONDS", 1), self.assertRaises(Problem):
            self.hello(HELLO + forever)
        self.assertLess(time.monotonic() - began, 30)

    def test_it_does_not_start(self):
        with self.assertRaises(Problem):
            devices_file.say_hello([str(ROOT / "no-such-program.exe")], "0.5.0", 1)

    def test_the_protocol_is_the_one_of_commander(self):
        source = (ROOT / "crates" / "wire" / "src" / "limits.rs").read_text(encoding="utf-8")
        self.assertIn(f"pub const PROTOCOL: u32 = {devices_file.protocol_of(ROOT)};", source)


TREE = """\
devices v0.0.0 (/home/x/commander/crates/devices)
serde_json v1.0.157
itoa v1.0.19
wire v0.0.0 (/home/x/commander/crates/wire)
serde_json v1.0.157 (*)
"""
NOTICES = "itoa 1.0.19 and serde_json 1.0.157 (MIT)\n\nThe standard library of Rust 1.101.0 (MIT)\n"
TOOLCHAIN = '[toolchain]\nchannel = "1.101.0"\n'


class CratesTest(unittest.TestCase):
    def test_every_crate_has_its_text(self):
        self.assertEqual(devices_file.crate_problems(TREE, NOTICES, TOOLCHAIN), [])

    def test_what_is_missing(self):
        for what, tree, notices, toolchain in (
            ("a new crate", TREE + "ryu v1.0.0\n", NOTICES, TOOLCHAIN),
            ("another version", TREE, NOTICES.replace("1.0.19", "1.0.190"), TOOLCHAIN),
            ("a longer name", TREE, NOTICES.replace("itoa", "my-itoa"), TOOLCHAIN),
            ("another Rust", TREE, NOTICES, TOOLCHAIN.replace("1.101.0", "1.102.0")),
            ("no Rust", TREE, NOTICES, ""),
            ("a crate that was left out", TREE + "sim v0.0.0 (/home/x/commander/crates/sim)\n", NOTICES, TOOLCHAIN),
            ("an odd line", TREE + "[build-dependencies]\n", NOTICES, TOOLCHAIN),
        ):
            with self.subTest(what):
                self.assertEqual(len(devices_file.crate_problems(tree, notices, toolchain)), 1)

    def test_the_notices_are_of_this_rust(self):
        notices = (ROOT / "screen" / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8")
        toolchain = (ROOT / "rust-toolchain.toml").read_text(encoding="utf-8")
        self.assertEqual(devices_file.crate_problems("", notices, toolchain), [])

    def test_no_source_takes_a_file_from_a_folder_that_was_left_out(self):
        folders = "|".join(devices_file.LEFT_OUT_FOLDERS)
        found = []
        for path in ROOT.glob("crates/*/src/**/*.rs"):
            if path.relative_to(ROOT).parts[1] in devices_file.LEFT_OUT_CRATES:
                continue
            lines = path.read_text(encoding="utf-8").splitlines()
            for i, line in enumerate(lines):
                if re.search(rf'"(?:\.\./)+(?:[\w-]+/)*(?:{folders})/', line):
                    if lines[i - 1].strip() != "#[cfg(test)]":
                        found.append(f"{path}: {line}")
        self.assertEqual(found, [])


class BuildTest(unittest.TestCase):
    def build(self, folder, tag="v0.5.0", code=0):
        made = Path(folder) / "target" / "x" / "release"
        made.mkdir(parents=True, exist_ok=True)
        (made / "commander-devices.exe").write_bytes(DATA)
        flags = {"RUSTFLAGS": "-C x", "CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS": "-C x", "CARGO_TARGET_DIR": ""}
        done = subprocess.CompletedProcess([], code)
        with mock.patch.dict(os.environ, flags), mock.patch.object(devices_file.subprocess, "run", return_value=done) as run:
            devices_file.build(folder, tag, Path(folder) / "out", "x")
        return run.call_args

    def test_the_build(self):
        with tempfile.TemporaryDirectory() as folder:
            command, how = self.build(folder)
            self.assertEqual(how["env"]["COMMANDER_DEVICES_VERSION"], "0.5.0")
            self.assertFalse([key for key in how["env"] if key.upper().endswith("RUSTFLAGS")])
            for word in ("--release", "--locked", "--bin", "commander-devices", "--target", "x"):
                self.assertIn(word, command[0])
            self.assertEqual((Path(folder) / "out" / OLD).read_bytes(), DATA)
            with self.assertRaises(Problem):
                self.build(folder)

    def test_a_build_that_fails(self):
        with tempfile.TemporaryDirectory() as folder:
            with self.assertRaises(Problem):
                self.build(folder, code=101)
            with self.assertRaises(Problem):
                self.build(folder, tag="v0.5.0-Beta")
            self.assertEqual(list((Path(folder) / "out").glob("*")), [])


class CommandLineTest(unittest.TestCase):
    def run_script(self, *args):
        done = subprocess.run([sys.executable, "-I", str(SCRIPT), *map(str, args)], capture_output=True)
        return done.returncode, done.stdout, done.stderr

    def test_the_text_for_commander(self):
        with tempfile.TemporaryDirectory() as folder:
            (Path(folder) / OLD).write_bytes(DATA)
            text = f"0.5.0:{digest(DATA)}"
            self.assertEqual(self.run_script("name", "v0.6.0", folder), (0, OLD.encode() + b"\n", b""))
            self.assertEqual(self.run_script("text", "v0.6.0", folder), (0, text.encode() + b"\n", b""))
            for data, code in ((f"MZ v0.5.0 {text} x", 0), ("MZ v0.5.0 0.5.0:", 1), (f"MZ {text[:-1]}", 1)):
                program_file = Path(folder) / "commander.exe"
                program_file.write_bytes(data.encode())
                self.assertEqual(self.run_script("built", "v0.6.0", folder, program_file)[0], code)

    def test_an_error_goes_to_the_log_of_the_job(self):
        with tempfile.TemporaryDirectory() as folder:
            for command in ("name", "text", "check", "hello"):
                code, out, err = self.run_script(command, "v0.5.0", folder)
                self.assertEqual((code, out), (1, b""))
                self.assertTrue(err.startswith(b"::error::"))
        self.assertEqual(self.run_script("name", "v0.5.0", ROOT / "no-such-folder")[0], 1)
        self.assertEqual(self.run_script()[0], 2)

    def find(self, answer, tag="v0.6.0"):
        with tempfile.TemporaryDirectory() as folder:
            told = Path(folder) / "output.txt"
            with mock.patch.dict(os.environ, {"GITHUB_OUTPUT": str(told)}), \
                    mock.patch.object(devices_file, "find", **answer), \
                    contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                code = devices_file.main(["find", tag, folder])
            return code, told.read_text(encoding="utf-8") if told.exists() else ""

    def test_the_job_hears_whether_to_build(self):
        self.assertEqual(self.find({"return_value": (True, "unchanged")}), (0, "build=false\n"))
        self.assertEqual(self.find({"return_value": (False, "new")}), (0, "build=true\n"))
        self.assertEqual(self.find({"side_effect": Problem("no answer")}), (1, ""))
        self.assertEqual(self.find({"return_value": (False, "new")}, "v0.6.0-RC"), (1, ""))


if __name__ == "__main__":
    unittest.main()

# SPDX-License-Identifier: GPL-2.0-or-later
import argparse
import hashlib
import http.client
import json
import os
import re
import shutil
import struct
import subprocess
import sys
import tempfile
import threading
import urllib.parse
import urllib.request
import xml.etree.ElementTree
from pathlib import Path

BUILD_NUMBER = 1

ROOT = Path(__file__).resolve().parents[2]
REPO = "Bananenbaas/commander"
RELEASES = f"https://api.github.com/repos/{REPO}/releases"
DOWNLOADS = f"https://github.com/{REPO}/releases/download/"
UPLOADER = "github-actions[bot]"
SUMS = "SHA256SUMS.txt"
PREFIX = "commander-devices-"
SUFFIX = ".exe"
TARGET = "x86_64-pc-windows-msvc"

MAX_VERSION = 64
MAX_FILE = 16 << 20
MAX_SUMS = 1 << 20
MAX_LIST = 32 << 20
PER_PAGE = 100
MAX_PAGES = 20
HTTP_SECONDS = 60
HELLO_SECONDS = 20
STOP_SECONDS = 10

INPUTS = (
    "crates",
    "Cargo.toml",
    "Cargo.lock",
    "rust-toolchain.toml",
    ".cargo/config.toml",
    ".github/scripts/devices_file.py",
)
LEFT_OUT_CRATES = ("tester", "sim", "standards")
LEFT_OUT_FOLDERS = ("tests", "examples", "fixtures", "cases")

LIBRARIES = (
    "advapi32.dll",
    "api-ms-win-core-synch-l1-2-0.dll",
    "bcryptprimitives.dll",
    "kernel32.dll",
    "msvcrt.dll",
    "ntdll.dll",
)
MANIFEST_KIND = 24
MANIFEST_NUMBER = 1
MANIFEST_TAGS = ["assembly", "trustInfo", "security", "requestedPrivileges", "requestedExecutionLevel"]
MANIFEST_RIGHTS = {"level": "asInvoker", "uiAccess": "false"}

NUMBER = "(?:0|[1-9][0-9]{0,17})"
WORD = f"(?:{NUMBER}|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)"
VERSION = re.compile(rf"({NUMBER})\.({NUMBER})\.({NUMBER})(?:-({WORD}(?:\.{WORD})*))?")
SUM_LINE = re.compile(r"([0-9A-Fa-f]{64})[ \t]+\*?(\S.*)")
CRATE = re.compile(r"(\S+) v(\S+)(?: \((.*)\))?")


class Problem(Exception):
    pass


def order_of(version):
    match = VERSION.fullmatch(version)
    if not match:
        return None
    words = match[4].split(".") if match[4] else []
    ranks = tuple((0, int(word), "") if word.isdigit() else (1, 0, word) for word in words)
    return int(match[1]), int(match[2]), int(match[3]), not words, ranks


def order_of_tag(tag):
    return order_of(tag[1:]) if tag.startswith("v") else None


def version_in(name):
    version = name[len(PREFIX):-len(SUFFIX)]
    if name != PREFIX + version + SUFFIX or len(version) > MAX_VERSION or version != version.lower():
        return None
    return version if order_of(version) else None


def is_file_of(name, tag):
    version, release = version_in(name), order_of_tag(tag)
    return version is not None and release is not None and order_of(version) <= release


def looks_like_ours(name):
    return name.lower().startswith(PREFIX) and name.lower().endswith(SUFFIX)


def new_name(tag):
    name = PREFIX + tag[1:] + SUFFIX
    if not is_file_of(name, tag):
        raise Problem(f"'{tag}' gives no name for the file: small letters, at most {MAX_VERSION} characters")
    return name


def the_file(folder, tag):
    names = sorted(path.name for path in Path(folder).iterdir() if looks_like_ours(path.name))
    if len(names) != 1:
        raise Problem(f"{folder} has {len(names)} files {PREFIX}*{SUFFIX}, and not one: {names}")
    if not is_file_of(names[0], tag):
        raise Problem(f"{names[0]} is no name for a file in the release {tag}")
    return Path(folder) / names[0]


def text_of(path):
    return f"{version_in(path.name)}:{hashlib.sha256(path.read_bytes()).hexdigest()}"


class Redirects(urllib.request.HTTPRedirectHandler):
    max_redirections = 3

    def __init__(self, is_allowed):
        self.is_allowed = is_allowed

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if not self.is_allowed(newurl):
            raise Problem(f"{req.full_url} leads to an address that isn't allowed: {newurl}")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def host_of(address):
    try:
        parts = urllib.parse.urlsplit(address)
        port = parts.port
    except ValueError:
        return ""
    return parts.hostname or "" if parts.scheme == "https" and port in (None, 443) else ""


def is_list_address(address):
    return host_of(address) == "api.github.com"


def is_file_address(address):
    host = host_of(address)
    return host == "github.com" or host.endswith(".githubusercontent.com")


class GitHub:
    def __init__(self, token="", handlers=()):
        self.token = token
        self.handlers = handlers

    def get(self, address, most, is_allowed, headers):
        opener = urllib.request.build_opener(Redirects(is_allowed), *self.handlers)
        request = urllib.request.Request(address, headers={"User-Agent": "commander-release", **headers})
        try:
            with opener.open(request, timeout=HTTP_SECONDS) as answer:
                data = answer.read(most + 1)
                expected = answer.headers.get("Content-Length")
        except (OSError, http.client.HTTPException) as err:
            raise Problem(f"No answer from {address}: {err}. Run the job again.") from err
        if len(data) > most:
            raise Problem(f"{address} is larger than {most} bytes")
        if expected is not None and expected != str(len(data)):
            raise Problem(f"{address} broke off after {len(data)} bytes. Run the job again.")
        return data

    def releases(self):
        headers = {"Accept": "application/vnd.github+json"}
        if self.token:
            headers["Authorization"] = f"Bearer {self.token}"
        found = []
        for page in range(1, MAX_PAGES + 1):
            address = f"{RELEASES}?per_page={PER_PAGE}&page={page}"
            data = self.get(address, MAX_LIST, is_list_address, headers)
            try:
                batch = json.loads(data)
            except ValueError as err:
                raise Problem(f"{address} gave no list of releases: {err}") from err
            if not isinstance(batch, list):
                raise Problem(f"{address} gave no list of releases")
            found += batch
            if len(batch) < PER_PAGE:
                return found
        raise Problem(f"{RELEASES} has more than {MAX_PAGES * PER_PAGE} releases")

    def file(self, tag, name, most):
        return self.get(f"{DOWNLOADS}{tag}/{name}", most, is_file_address, {})


def last_with_file(releases, tag):
    below = order_of_tag(tag) if tag else None
    best = None
    for release in releases:
        order = order_of_tag(release["tag_name"])
        if release["draft"] or not release["published_at"] or order is None or below is not None and order >= below:
            continue
        names = [asset["name"] for asset in release["assets"] if looks_like_ours(asset["name"])]
        if len(names) == 1 and is_file_of(names[0], release["tag_name"]) and (best is None or order > best[0]):
            best = order, release, names[0]
    return best and best[1:]


def paths_that_count():
    left_out = [f":(exclude)crates/{crate}" for crate in LEFT_OUT_CRATES]
    left_out += [f":(exclude,glob)crates/*/{folder}/**" for folder in LEFT_OUT_FOLDERS]
    return [*INPUTS, *left_out]


def git(root, *args):
    done = subprocess.run(["git", *args], cwd=root, capture_output=True, text=True, encoding="utf-8", errors="replace")
    if done.returncode not in (0, 1):
        raise Problem(f"git {args[0]} ended with {done.returncode}: {done.stderr.strip()}")
    return done


def is_unchanged_since(root, version):
    tag = f"refs/tags/v{version}"
    if git(root, "show-ref", "--verify", "--quiet", tag).returncode:
        return False
    return git(root, "diff", "--quiet", f"{tag}^{{commit}}", "HEAD", "--", *paths_that_count()).returncode == 0


def listed_sum(sums, name):
    lines = [SUM_LINE.fullmatch(line.strip()) for line in sums.decode("utf-8", "replace").splitlines()]
    found = [line[1].lower() for line in lines if line and line[2] == name]
    if len(found) != 1:
        raise Problem(f"{SUMS} has {len(found)} lines for {name}, and not one")
    return found[0]


def fetch_old(github, release, name, folder):
    tag = release["tag_name"]
    for wanted in (name, SUMS):
        who = [asset["uploader"]["login"] for asset in release["assets"] if asset["name"] == wanted]
        if who != [UPLOADER]:
            raise Problem(f"{wanted} of {tag} was uploaded by {who}, and not once by {UPLOADER}. "
                          "Find out why before you raise BUILD_NUMBER for a new file.")
    expected = listed_sum(github.file(tag, SUMS, MAX_SUMS), name)
    data = github.file(tag, name, MAX_FILE)
    digest = hashlib.sha256(data).hexdigest()
    if digest != expected:
        raise Problem(f"{name} of {tag} has SHA-256 {digest}, and {SUMS} says {expected}. "
                      "Find out why before you raise BUILD_NUMBER for a new file.")
    Path(folder).mkdir(parents=True, exist_ok=True)
    (Path(folder) / name).write_bytes(data)


def find(github, root, tag, folder):
    last = last_with_file(github.releases(), tag)
    if last is None:
        return False, "new: no earlier release has this file"
    release, name = last
    version = version_in(name)
    if not is_unchanged_since(root, version):
        return False, f"new: changed since v{version}, or that tag isn't here"
    fetch_old(github, release, name, folder)
    return True, f"unchanged since v{version}: {name} from {release['tag_name']}"


def build(root, tag, folder, target):
    name = new_name(tag)
    folder = Path(folder)
    folder.mkdir(parents=True, exist_ok=True)
    if any(looks_like_ours(path.name) for path in folder.iterdir()):
        raise Problem(f"{folder} already has a file {PREFIX}*{SUFFIX}")
    env = {key: value for key, value in os.environ.items() if not key.upper().endswith("RUSTFLAGS")}
    env["COMMANDER_DEVICES_VERSION"] = version_in(name)
    made_in = Path(env.get("CARGO_TARGET_DIR") or Path(root) / "target")
    command = ["cargo", "build", "--release", "--locked", "-p", "devices", "--bin", "commander-devices",
               "--target", target, "--target-dir", str(made_in)]
    try:
        done = subprocess.run(command, cwd=root, env=env).returncode
    except OSError as err:
        raise Problem(f"cargo didn't start: {err}") from err
    if done:
        raise Problem(f"cargo build ended with {done}")
    shutil.copyfile(made_in / target / "release" / "commander-devices.exe", folder / name)
    return f"built {name} for {target}, build number {BUILD_NUMBER}"


class Image:
    def __init__(self, data):
        self.data = data
        if data[:2] != b"MZ":
            raise ValueError("no program")
        self.header = self.number("<I", 0x3c)
        kind = self.number("<H", self.header + 4), self.number("<H", self.header + 24)
        if data[self.header:self.header + 4] != b"PE\0\0" or kind != (0x8664, 0x20b):
            raise ValueError("no program for 64-bit Windows")

    def number(self, form, at):
        return struct.unpack_from(form, self.data, at)[0]

    def directory(self, which):
        return self.number("<I", self.header + 24 + 112 + which * 8)

    def place(self, address):
        sections = self.header + 24 + self.number("<H", self.header + 20)
        for at in range(sections, sections + 40 * self.number("<H", self.header + 6), 40):
            size, start, raw = (self.number("<I", at + offset) for offset in (16, 12, 20))
            if start <= address < start + size:
                return raw + address - start
        raise ValueError(f"nothing is at {address:#x}")

    def text(self, at):
        return self.data[at:self.data.index(b"\0", at)].decode("ascii").lower()

    def libraries(self):
        if self.directory(13):
            raise ValueError("it loads libraries later on")
        at = self.place(self.directory(1))
        names = []
        while self.number("<I", at + 12):
            names.append(self.text(self.place(self.number("<I", at + 12))))
            at += 20
        return names

    def resources(self, kind, number):
        if not self.directory(2):
            return []
        top = self.place(self.directory(2))

        def entries(table):
            count = self.number("<H", table + 12) + self.number("<H", table + 14)
            for at in range(table + 16, table + 16 + 8 * count, 8):
                yield self.number("<I", at), top + (self.number("<I", at + 4) & 0x7fffffff)

        found = []
        for this_kind, numbers in entries(top):
            for this_number, languages in entries(numbers) if this_kind == kind else ():
                for _, at in entries(languages) if this_number == number else ():
                    start, size = self.place(self.number("<I", at)), self.number("<I", at + 4)
                    if start + size > len(self.data):
                        raise ValueError("it broke off")
                    found.append(self.data[start:start + size])
        return found


def manifest_problem(manifests):
    if len(manifests) != 1:
        return f"it has {len(manifests)} manifests inside it, and not one"
    try:
        parts = list(xml.etree.ElementTree.fromstring(manifests[0]).iter())
    except xml.etree.ElementTree.ParseError as err:
        return f"its manifest can't be read: {err}"
    if [part.tag.rpartition("}")[2] for part in parts] != MANIFEST_TAGS or parts[-1].attrib != MANIFEST_RIGHTS:
        return f"its manifest asks for more than to run as it is: {manifests[0]!r}"
    return ""


def check(path):
    data = path.read_bytes()
    if not 0 < len(data) <= MAX_FILE:
        raise Problem(f"{path.name} has {len(data)} bytes, and Commander takes 1 to {MAX_FILE}")
    try:
        image = Image(data)
        names, manifests = image.libraries(), image.resources(MANIFEST_KIND, MANIFEST_NUMBER)
    except (ValueError, struct.error) as err:
        raise Problem(f"{path.name} can't be read: {err}") from err
    if problem := manifest_problem(manifests):
        raise Problem(f"{path.name} can take libraries from the program's own folder: {problem}")
    wrong = [name for name in names if name not in LIBRARIES]
    if wrong or not names:
        raise Problem(f"{path.name} needs libraries that Windows can take from the program's own folder: {wrong}")
    return f"{path.name}: {len(data)} bytes, SHA-256 {hashlib.sha256(data).hexdigest()}, needs {', '.join(names)}"


def protocol_of(root):
    kinds = json.loads((Path(root) / "crates" / "wire" / "cases" / "kinds.json").read_text(encoding="utf-8"))
    return kinds["limits"]["protocol"]


def say_hello(program, version, protocol):
    hello = {"id": 1, "call": "hello", "within": 15000,
             "args": {"protocol": protocol, "log": "info", "families": ["razer"]}}
    stop = {"id": 2, "call": "stop", "within": 1000, "args": {"why": "quit"}}
    try:
        running = subprocess.Popen(program, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    except OSError as err:
        raise Problem(f"it didn't start: {err}") from err
    late = threading.Timer(HELLO_SECONDS, running.kill)
    late.start()
    try:
        running.stdin.write(json.dumps(hello).encode() + b"\n")
        running.stdin.flush()
        line = running.stdout.readline()
        late.cancel()
        rest = running.communicate(json.dumps(stop).encode() + b"\n", timeout=STOP_SECONDS)[0]
    except (OSError, subprocess.TimeoutExpired) as err:
        raise Problem(f"it broke off, or didn't stop: {err}") from err
    finally:
        late.cancel()
        running.kill()
        running.wait()
    try:
        answer = json.loads(line)["result"]
        said = answer["version"], answer["protocol"]
    except (ValueError, KeyError, TypeError) as err:
        raise Problem(f"it gave no answer to hello: {line!r}") from err
    if said != (version, protocol):
        raise Problem(f"it says version {said[0]} and protocol {said[1]}, not {version} and {protocol}")
    if running.returncode:
        raise Problem(f"it ended with {running.returncode} after {rest!r}")
    return f"it says hello as {version}, and stops"


def built_in(path, program):
    text = text_of(path)
    if text.encode() not in Path(program).read_bytes():
        raise Problem(f"{program} doesn't hold {text}")
    return f"{program} holds {text}"


def crate_problems(tree, notices, toolchain):
    problems = []
    for line in sorted({line.removesuffix(" (*)").strip() for line in tree.splitlines()}):
        match = CRATE.fullmatch(line)
        if not match:
            problems.append(f"not a crate: {line!r}")
        elif match[3]:
            if match[1] in LEFT_OUT_CRATES:
                problems.append(f"{match[1]} is in the file, so it can't be in LEFT_OUT_CRATES")
        elif not re.search(rf"(?<![\w-]){re.escape(match[1])} {re.escape(match[2])}(?![\w.+-])", notices):
            problems.append(f"{match[1]} {match[2]} isn't in THIRD-PARTY-NOTICES.txt")
    channel = re.search(r'^channel = "([^"]+)"', toolchain, re.MULTILINE)
    if not channel or f"The standard library of Rust {channel[1]} " not in notices:
        problems.append("the standard library of this Rust isn't in THIRD-PARTY-NOTICES.txt")
    return problems


def crates(root, target):
    command = ["cargo", "tree", "--locked", "-p", "devices", "--target", target,
               "-e", "normal,no-proc-macro", "--prefix", "none", "--format", "{p}"]
    done = subprocess.run(command, cwd=root, stdout=subprocess.PIPE, text=True, encoding="utf-8")
    if done.returncode or not done.stdout.strip():
        raise Problem(f"cargo tree ended with {done.returncode}")
    notices = (Path(root) / "screen" / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8")
    toolchain = (Path(root) / "rust-toolchain.toml").read_text(encoding="utf-8")
    problems = crate_problems(done.stdout, notices, toolchain)
    if problems:
        raise Problem("; ".join(problems))
    return "every crate in the file has its license text"


def tell_workflow(key, value):
    path = os.environ.get("GITHUB_OUTPUT")
    if path:
        with open(path, "a", encoding="utf-8", newline="\n") as f:
            f.write(f"{key}={value}\n")


def run_find(args):
    new_name(args.tag)
    if Path(args.folder).exists() and any(looks_like_ours(path.name) for path in Path(args.folder).iterdir()):
        raise Problem(f"{args.folder} already has a file {PREFIX}*{SUFFIX}")
    unchanged, why = find(GitHub(os.environ.get("GH_TOKEN", "")), ROOT, args.tag, args.folder)
    tell_workflow("build", "false" if unchanged else "true")
    return why


def run_now(_):
    with tempfile.TemporaryDirectory() as folder:
        return "A release would ship: " + find(GitHub(os.environ.get("GH_TOKEN", "")), ROOT, "", folder)[1]


def run_hello(args):
    path = the_file(args.folder, args.tag)
    return say_hello([str(path.resolve())], version_in(path.name), protocol_of(ROOT))


def parser():
    top = argparse.ArgumentParser(description="The file commander-devices-<version>.exe of a release.")
    commands = top.add_subparsers(required=True, metavar="command")

    def command(name, run, text, has_file=True):
        one = commands.add_parser(name, help=text, description=text)
        one.set_defaults(run=run)
        if has_file:
            one.add_argument("tag", help="the tag of the release, such as v0.5.0")
            one.add_argument("folder", help="the folder of the file")
        return one

    command("find", run_find, "Fetch the file of an earlier release when nothing in it changed since.")
    command("build", lambda args: build(ROOT, args.tag, args.folder, args.target), "Build a new file."
            ).add_argument("--target", default=TARGET)
    command("check", lambda args: check(the_file(args.folder, args.tag)), "Look at its size, its manifest and its libraries.")
    command("hello", run_hello, "Start it, and compare the version it says with its name.")
    command("name", lambda args: the_file(args.folder, args.tag).name, "Print its name.")
    command("text", lambda args: text_of(the_file(args.folder, args.tag)), "Print the text for commander.exe.")
    command("built", lambda args: built_in(the_file(args.folder, args.tag), args.program),
            "Look whether commander.exe holds that text.").add_argument("program")
    command("crates", lambda args: crates(ROOT, args.target), "Look whether each crate in it has its license text.",
            has_file=False).add_argument("--target", default=TARGET)
    command("now", run_now, "Say whether a release would ship a new file now.", has_file=False)
    return top


def main(argv):
    args = parser().parse_args(argv)
    try:
        print(args.run(args), flush=True)
    except (OSError, Problem) as err:
        print(f"::error::{err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.stdout.reconfigure(newline="\n")
    sys.exit(main(sys.argv[1:]))

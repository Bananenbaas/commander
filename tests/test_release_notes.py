# SPDX-License-Identifier: GPL-2.0-or-later
import importlib.util
import os
import subprocess
import sys
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(ROOT, ".github", "scripts", "release_notes.py")

spec = importlib.util.spec_from_file_location("release_notes", SCRIPT)
release_notes = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release_notes)

A = "a" * 64
B = "b" * 64

CHANGELOG = """\
# Changelog

## [Unreleased]

### Changed
- Not released yet.

## [0.2.0-beta.2] - 2026-12-04

### Highlights
- The first thing.
- The second thing.

### Added
- A long entry
  over two lines.

## [0.2.0-beta.1] - 2026-12-02

### Highlights
- The oldest thing.

### Fixed
- A detail.
"""

SUMS = f"{A}  Commander-Setup-0.2.0-beta.2.exe\n{B}  commander-windows-amd64.exe\n"

SCANS = (f"- [`Commander-Setup-0.2.0-beta.2.exe`](https://www.virustotal.com/gui/file/{A})\n"
         f"- [`commander-windows-amd64.exe`](https://www.virustotal.com/gui/file/{B})\n")

HEAD = """\
## Highlights

- The first thing.
- The second thing.

Full details: [CHANGELOG](https://github.com/Bananenbaas/commander/blob/v0.2.0-beta.2/CHANGELOG.md).

## Downloads

- Most users: the Setup.
- No install: the portable zip.
- Already running Commander: it updates itself.
- `commander-devicetest.exe`: the device test, to help add a device.
- `commander-writetest.exe`: the guided write test, for an Elgato Stream Deck XL.

The executables are not code-signed, so Windows SmartScreen may warn before the first start.

<details>
"""

TABLE = f"""\

Check a download: `Get-FileHash <file> -Algorithm SHA256` (PowerShell) or `sha256sum <file>`.

| File | SHA-256 |
|---|---|
| `Commander-Setup-0.2.0-beta.2.exe` | `{A}` |
| `commander-windows-amd64.exe` | `{B}` |
"""

WITH_SCANS = HEAD + "<summary>SHA-256 checksums and VirusTotal</summary>\n" + TABLE + f"""\

VirusTotal scans of these exact files:

- [`Commander-Setup-0.2.0-beta.2.exe`](https://www.virustotal.com/gui/file/{A})
- [`commander-windows-amd64.exe`](https://www.virustotal.com/gui/file/{B})

</details>
"""

WITHOUT_SCANS = HEAD + "<summary>SHA-256 checksums</summary>\n" + TABLE + "\n</details>\n"


class ReleaseNotesTest(unittest.TestCase):
    def test_notes_byte_for_byte(self):
        self.assertEqual(release_notes.notes("v0.2.0-beta.2", CHANGELOG, SUMS, SCANS), WITH_SCANS)

    def test_no_virustotal_list(self):
        self.assertEqual(release_notes.notes("v0.2.0-beta.2", CHANGELOG, SUMS), WITHOUT_SCANS)
        self.assertEqual(release_notes.notes("v0.2.0-beta.2", CHANGELOG, SUMS, "\n"), WITHOUT_SCANS)

    def test_missing_highlights_fails(self):
        changelog = CHANGELOG.replace("### Highlights\n- The first thing.\n- The second thing.\n\n", "")
        with self.assertRaises(release_notes.NotesError) as raised:
            release_notes.notes("v0.2.0-beta.2", changelog, SUMS)
        self.assertIn("### Highlights", str(raised.exception))

    def test_highlights_of_another_version_do_not_count(self):
        changelog = CHANGELOG.replace("### Highlights\n- The first thing.\n- The second thing.\n\n", "")
        self.assertEqual(release_notes.highlights(changelog, "0.2.0-beta.1"), ["- The oldest thing."])
        with self.assertRaises(release_notes.NotesError):
            release_notes.highlights(changelog, "0.2.0-beta.2")

    def test_empty_highlights_fails(self):
        changelog = CHANGELOG.replace("- The first thing.\n- The second thing.\n", "")
        with self.assertRaises(release_notes.NotesError):
            release_notes.notes("v0.2.0-beta.2", changelog, SUMS)

    def test_missing_version_fails(self):
        with self.assertRaises(release_notes.NotesError) as raised:
            release_notes.notes("v0.3.0", CHANGELOG, SUMS)
        self.assertIn("## [0.3.0]", str(raised.exception))
        # 0.2.0 is not 0.2.0-beta.2.
        with self.assertRaises(release_notes.NotesError):
            release_notes.notes("v0.2.0", CHANGELOG, SUMS)

    def test_last_section_of_the_file(self):
        self.assertEqual(release_notes.highlights(CHANGELOG, "0.2.0-beta.1"), ["- The oldest thing."])
        only = "## [0.1.0] - 2026-11-01\n\n### Highlights\n- The only thing."
        self.assertEqual(release_notes.highlights(only, "0.1.0"), ["- The only thing."])

    def test_binary_mark_and_upper_case(self):
        sums = f"{A.upper()} *Commander-Setup-0.2.0-beta.2.exe\r\n{B}  commander-windows-amd64.exe\n\n"
        self.assertEqual(release_notes.checksums(sums), [
            ("Commander-Setup-0.2.0-beta.2.exe", A),
            ("commander-windows-amd64.exe", B),
        ])
        self.assertEqual(release_notes.notes("v0.2.0-beta.2", CHANGELOG, sums, SCANS), WITH_SCANS)

    def test_bad_sums_fail(self):
        for sums in ("", "abc  file.exe\n", A + "\n"):
            with self.assertRaises(release_notes.NotesError):
                release_notes.checksums(sums)

    def test_odd_tag_fails(self):
        with self.assertRaises(release_notes.NotesError):
            release_notes.notes("nightly", CHANGELOG, SUMS)

    def run_script(self, files, with_scans=True):
        with tempfile.TemporaryDirectory() as folder:
            paths = {}
            for name, text in files.items():
                paths[name] = os.path.join(folder, name)
                with open(paths[name], "w", encoding="utf-8", newline="\n") as f:
                    f.write(text)
            args = [sys.executable, "-I", SCRIPT, "v0.2.0-beta.2", paths["CHANGELOG.md"], paths["SHA256SUMS.txt"]]
            if with_scans:
                args.append(os.path.join(folder, "virustotal.md"))
            return subprocess.run(args, capture_output=True)

    def test_command_line(self):
        files = {"CHANGELOG.md": CHANGELOG, "SHA256SUMS.txt": SUMS, "virustotal.md": SCANS}
        done = self.run_script(files)
        self.assertEqual(done.returncode, 0)
        self.assertEqual(done.stdout, WITH_SCANS.encode("utf-8"))
        del files["virustotal.md"]
        self.assertEqual(self.run_script(files).stdout, WITHOUT_SCANS.encode("utf-8"))
        self.assertEqual(self.run_script(files, with_scans=False).stdout, WITHOUT_SCANS.encode("utf-8"))

    def test_command_line_fails_without_highlights(self):
        changelog = CHANGELOG.replace("### Highlights\n- The first thing.\n", "### Changed\n- The first thing.\n")
        done = self.run_script({"CHANGELOG.md": changelog, "SHA256SUMS.txt": SUMS})
        self.assertEqual(done.returncode, 1)
        self.assertEqual(done.stdout, b"")
        self.assertIn(b"### Highlights", done.stderr)


if __name__ == "__main__":
    unittest.main()

# SPDX-License-Identifier: GPL-2.0-or-later
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WORKFLOWS = ROOT / ".github" / "workflows"
SCRIPT = "devices_file.py"
GO_TEST = "TestTheRealProgramSaysHelloPingsAndStops"

ACTIONS = {
    "ci.yml": {"actions/checkout", "actions/setup-go", "actions/setup-python"},
    "release.yml": {"actions/checkout", "actions/setup-go", "actions/upload-artifact", "actions/download-artifact"},
}
FILES = {
    "Commander-Setup-${version}.exe",
    "Commander-Portable-${version}.zip",
    "commander-windows-amd64.exe",
    "${devices}",
    "commander-devicetest.exe",
    "kb7screen-cli.zip",
}


def read(name):
    return (WORKFLOWS / name).read_text(encoding="utf-8")


def parts(text, indent, mark):
    pieces = re.split(rf"^{indent}{mark}", text, flags=re.MULTILINE)
    return pieces[1:]


def jobs(name):
    text = read(name).split("\njobs:\n", 1)[1]
    pieces = re.split(r"^  ([a-z]+):\n", text, flags=re.MULTILINE)
    return dict(zip(pieces[1::2], pieces[2::2]))


def steps(job):
    return parts(job.split("\n    steps:\n", 1)[1], "      ", "- ")


def step(job, name):
    found = [one for one in steps(job) if one.startswith(f"name: {name}\n")]
    if len(found) != 1:
        raise AssertionError(f"{len(found)} steps are named {name}")
    return found[0]


def rights(job):
    block = re.search(r"^    permissions:\n((?:      .+\n)+)", job, re.MULTILINE)
    return block[1].split("\n")[:-1] if block else None


def files_after(command, text):
    words = text.split(command, 1)[1].replace("\\\n", " ").split("\n", 1)[0]
    return [word.strip('"').removeprefix("dist/") for word in words.split(">")[0].split()
            if not word.startswith("--")]


class EveryWorkflowTest(unittest.TestCase):
    def test_the_actions_are_known_and_pinned(self):
        for name, known in ACTIONS.items():
            with self.subTest(name):
                used = re.findall(r"uses: (.+)", read(name))
                self.assertEqual({one.split("@")[0] for one in used}, known)
                for one in used:
                    self.assertRegex(one, r"^[\w./-]+@[0-9a-f]{40} # v\d+\.\d+\.\d+$")

    def test_a_job_has_the_rights_it_needs_and_no_more(self):
        for name in ACTIONS:
            self.assertIn("\npermissions: {}\n", read(name))
            for job, text in jobs(name).items():
                with self.subTest(name, job=job):
                    may = "write" if (name, job) == ("release.yml", "publish") else "read"
                    self.assertEqual(rights(text), [f"      contents: {may}"])
                    self.assertEqual(text.count("actions/checkout@"), text.count("persist-credentials: false"))

    def test_the_token_goes_to_the_steps_that_need_it(self):
        with_token = {
            "ci.yml": {"What a release would ship now"},
            "release.yml": {"Look for an unchanged file", "Publish"},
        }
        for name, known in with_token.items():
            found = {one.split("\n")[0].removeprefix("name: ")
                     for text in jobs(name).values() for one in steps(text) if "token" in one}
            self.assertEqual(found, known)
            self.assertEqual(read(name).count("github.token"), len(known))

    def test_nothing_switches_off_the_way_the_file_is_linked(self):
        for name in ACTIONS:
            self.assertNotIn("RUSTFLAGS", read(name))
        config = (ROOT / ".cargo" / "config.toml").read_text(encoding="utf-8")
        flags = '["-C", "target-feature=+crt-static", "-C", "link-arg=/MANIFEST:EMBED"]'
        self.assertIn(f"[target.x86_64-pc-windows-msvc]\nrustflags = {flags}\n", config)

    def test_the_go_test_of_the_file_is_there_and_has_to_run(self):
        source = (ROOT / "screen" / "internal" / "guest" / "github_test.go").read_text(encoding="utf-8")
        self.assertIn(f"func {GO_TEST}(t *testing.T) {{", source)
        self.assertIn('"COMMANDER_DEVICES_EXE"', source)
        for name in ACTIONS:
            text = jobs(name)["rust"]
            self.assertIn(f"-run '^{GO_TEST}$' ./internal/guest | tee", text)
            self.assertIn(f"grep -q '^--- PASS: {GO_TEST}'", text)
            self.assertIn("COMMANDER_DEVICES_EXE=", text)

    def test_ci_does_with_the_file_what_a_release_does(self):
        for command in ("crates", "build", "check", "hello", "name"):
            self.assertIn(f"{SCRIPT} {command}", jobs("ci.yml")["rust"])
            self.assertIn(f"{SCRIPT} {command}", jobs("release.yml")["rust"])
        self.assertIn(f"{SCRIPT} built", jobs("ci.yml")["rust"])
        self.assertIn("-X main.devices=${text}", jobs("ci.yml")["rust"])

    def test_the_whole_history_is_there_for_the_comparison(self):
        for name in ACTIONS:
            self.assertIn("fetch-depth: 0\n", jobs(name)["rust"])


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        self.jobs = jobs("release.yml")

    def test_the_order_of_the_jobs(self):
        needs = {name: re.findall(r"^    needs: (.+)", text, re.MULTILINE) for name, text in self.jobs.items()}
        self.assertEqual(needs, {"rust": [], "build": ["rust"], "package": ["build"], "publish": ["[build, package]"]})

    def test_the_highlights_come_first(self):
        named = [one for one in steps(self.jobs["rust"]) if one.startswith("name: ")]
        self.assertTrue(named[0].startswith("name: Highlights\n"))

    def test_it_builds_only_what_changed(self):
        self.assertIn("if: steps.old.outputs.build == 'true'", step(self.jobs["rust"], "Build"))
        self.assertIn("id: old\n", step(self.jobs["rust"], "Look for an unchanged file"))
        self.assertNotIn("if:", step(self.jobs["rust"], "Check"))

    def test_eight_files_and_six_sums(self):
        summed = files_after("sha256sum ", step(self.jobs["publish"], "Checksums"))
        self.assertEqual((len(summed), set(summed)), (6, FILES))
        published = files_after("--notes-file notes.md \\\n", step(self.jobs["publish"], "Publish"))
        self.assertEqual((len(published), set(published)), (8, FILES | {"LICENSES.zip", "SHA256SUMS.txt"}))
        for name in ("Checksums", "Publish"):
            self.assertIn('devices="$(python3 ', step(self.jobs["publish"], name))
            self.assertIn(f'{SCRIPT} name "${{TAG}}"', step(self.jobs["publish"], name))

    def test_commander_gets_the_sum_of_the_file_and_is_looked_at(self):
        text = step(self.jobs["build"], "Build")
        order = [text.index(part) for part in (
            f'devices="$(python3 ../.github/scripts/{SCRIPT} text "${{TAG}}" ../dist)"',
            "-X main.devices=${devices} -H=windowsgui",
            "-o ../dist/commander-windows-amd64.exe ./cmd/commander",
            f'{SCRIPT} built "${{TAG}}" ../dist ../dist/commander-windows-amd64.exe',
        )]
        self.assertEqual(sorted(order), order)
        self.assertEqual(text.count("main.devices="), 1)
        source = (ROOT / "screen" / "cmd" / "commander" / "commander.go").read_text(encoding="utf-8")
        self.assertIn('\n\tdevices = ""\n', source)

    def test_the_file_is_looked_at_again_before_it_is_packed(self):
        text = self.jobs["package"]
        self.assertLess(text.index(f"{SCRIPT} built $env:TAG dist dist\\commander-windows-amd64.exe"),
                        text.index("- name: Setup\n"))
        packed = step(text, "Portable zip")
        self.assertIn("Copy-Item dist\\commander-devices-*.exe $stage\n", packed)
        self.assertIn("if (@($names -like 'commander-devices-*.exe').Count -ne 1) { throw ", packed)

    def test_each_job_takes_what_an_earlier_one_made_by_name(self):
        given, taken = {}, {}
        for name, text in self.jobs.items():
            for one in steps(text):
                artifact = re.search(r"^          name: (\w+)$", one, re.MULTILINE)
                if "upload-artifact@" in one:
                    given[artifact[1]] = name
                    self.assertIn("if-no-files-found: error", one)
                if "download-artifact@" in one:
                    taken.setdefault(name, []).append(artifact[1])
        self.assertEqual(given, {"devices": "rust", "dist": "build", "package": "package"})
        self.assertEqual(taken, {"build": ["devices"], "package": ["dist"], "publish": ["dist", "package"]})


if __name__ == "__main__":
    unittest.main()

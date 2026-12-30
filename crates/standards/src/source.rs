// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree;

const LICENSE: &str = "SPDX-License-Identifier: GPL-2.0-or-later";
const MOST_LINES: usize = 600;
const OPENS_A_DEVICE: &[&str] = &[
    "std::fs",
    "std::os",
    "std::net",
    "std::process",
    "extern \"",
    "unsafe",
];

const TESTER: &str = "crates/tester/";
const STARTS_THE_TESTER: &str = "crates/tester/src/main.rs";
const MAY_SAY: &[(&str, &str)] = &[
    ("crates/tester/src/file.rs", "std::fs"),
    (STARTS_THE_TESTER, "std::process::ExitCode"),
];
const ONLY_THE_TESTER: &[(&str, &[&str])] = &[
    (
        "try_out",
        &[
            "crates/model/src/rights.rs",
            "crates/model/tests/rights.rs",
            "crates/hid/src/checks.rs",
            "crates/hid/src/port.rs",
            "crates/hid/tests/checks.rs",
            "crates/family-razer/src/session.rs",
            "crates/family-razer/src/session_tests.rs",
        ],
    ),
    (
        "take_not_set_as_off",
        &["crates/hid/src/lease.rs", "crates/hid/tests/watch.rs"],
    ),
];
const NAMED_TESTS: &[(&str, &str)] = &[
    ("crates/devices/tests/imports.rs", "std::fs"),
    ("crates/devices/tests/program.rs", "std::process"),
];
const TO_STDOUT: &[&str] = &["print!(", "println!(", "stdout()"];
const HAS_STDOUT: &[&str] = &["crates/devices/src/main.rs", STARTS_THE_TESTER];

fn problems(path: &str, text: &str) -> Vec<String> {
    let mut found = Vec::new();
    let mut wrong = |what: &str| found.push(format!("{path} {what}"));
    let data = path.ends_with(".json") || path.ends_with(".jsonl");
    let license = |l: &str| l.ends_with(LICENSE) || data && l.contains(LICENSE);
    if !text.lines().next().is_some_and(license) {
        wrong("has no license line");
    }
    if text.contains(['\u{2013}', '\u{2014}']) {
        wrong("has a long dash");
    }
    if !path.ends_with(".rs") {
        return found;
    }
    let windows = path.starts_with("crates/hid/src/win/");
    if has_a_comment(text, windows) {
        wrong("has a comment");
    }
    if text.lines().filter(|l| !l.trim().is_empty()).count() > MOST_LINES {
        wrong("is too long");
    }
    if path.starts_with("crates/standards/") {
        return found;
    }
    let allowed = MAY_SAY.iter().filter(|(known, _)| *known == path);
    let rest = allowed.fold(text.to_string(), |text, (_, word)| text.replace(word, ""));
    let outside = OPENS_A_DEVICE.iter().filter(|_| !windows);
    for word in outside.filter(|word| rest.contains(**word)) {
        if !NAMED_TESTS.contains(&(path, *word)) {
            wrong(&format!("has {word}"));
        }
    }
    let writes = TO_STDOUT.iter().any(|word| text.contains(word));
    if writes && path.contains("/src/") && !HAS_STDOUT.contains(&path) {
        wrong("writes to stdout, where only messages may go");
    }
    if path.contains("/tests/") && text.contains("of_this_computer") {
        wrong("opens a real device in a test");
    }
    let real = text.contains("of_this_computer") && path.starts_with(TESTER);
    if real && !path.contains("/tests/") && path != STARTS_THE_TESTER {
        wrong("asks for the real devices outside of main.rs");
    }
    for (word, at_home) in ONLY_THE_TESTER {
        let may = path.starts_with(TESTER) || at_home.contains(&path);
        if text.contains(word) && !may {
            wrong(&format!("has {word}, which is only for the tester"));
        }
    }
    let at_the_border = ["crates/hid/", "crates/sim/"];
    if text.contains("border") && !at_the_border.iter().any(|start| path.starts_with(start)) {
        wrong("goes around the port");
    }
    let family = path.starts_with("crates/family-");
    let gate = family && path.ends_with("/src/gate.rs");
    if gate && (text.contains("packet::") || text.contains("::packet")) {
        wrong("uses the packets it has to check");
    }
    if text.contains(" Gate for ") && !gate && !path.contains("/tests/") {
        wrong("makes a gate outside of a gate.rs");
    }
    found
}

fn has_a_comment(text: &str, safety_allowed: bool) -> bool {
    let mut in_a_note = false;
    text.lines().skip(1).any(|line| {
        let start = line.trim_start();
        let note = start.starts_with("// SAFETY: ") || in_a_note && start.starts_with("// ");
        in_a_note = safety_allowed && note;
        is_comment(line) && !in_a_note
    })
}

fn is_comment(line: &str) -> bool {
    let start = line.trim_start();
    start.starts_with("//") || start.starts_with("/*") || line.contains(concat!(" /", "/ "))
}

#[test]
fn every_file_keeps_to_the_rules() {
    let found: Vec<String> = tree::files()
        .iter()
        .flat_map(|file| problems(&file.path, &file.text))
        .collect();
    assert_eq!(found, Vec::<String>::new());
}

#[test]
fn a_data_file_has_the_license_in_its_first_line() {
    let line = format!("{{\"license\": \"{LICENSE}\"}}\n{{}}\n");
    for path in ["crates/x/cases/a.json", "crates/x/cases/a.jsonl"] {
        assert_eq!(problems(path, &line), Vec::<String>::new());
        assert_eq!(problems(path, &format!("{{}}\n{line}")).len(), 1);
    }
    assert_eq!(problems("crates/x/a.toml", &line).len(), 1);
}

#[test]
fn only_the_program_itself_has_stdout() {
    let text = |line: &str| format!("// {LICENSE}\n\nfn a() {{ {line} }}\n");
    for line in ["println!(\"a\");", "print!(\"a\");", "io::stdout();"] {
        assert_eq!(problems("crates/x/src/lib.rs", &text(line)).len(), 1);
        assert!(problems("crates/devices/src/main.rs", &text(line)).is_empty());
        assert!(problems("crates/x/examples/a.rs", &text(line)).is_empty());
    }
}

#[test]
fn only_the_named_tests_start_the_program_or_read_its_file() {
    for (path, word) in NAMED_TESTS {
        let text = format!("// {LICENSE}\n\nuse {word};\n");
        assert_eq!(problems(path, &text), Vec::<String>::new());
        assert_eq!(problems("crates/devices/tests/other.rs", &text).len(), 1);
        let other = format!("// {LICENSE}\n\nuse std::net;\n");
        assert_eq!(problems(path, &other).len(), 1);
    }
}

#[test]
fn a_mistake_in_a_file_is_found() {
    let gate = "crates/family-x/src/gate.rs";
    let good = format!("// {LICENSE}\n\nimpl Gate for X {{}}\n");
    assert_eq!(problems(gate, &good), Vec::<String>::new());
    let lib = "crates/family-x/src/lib.rs";
    for (path, more) in [
        (gate, "use crate::packet;"),
        (gate, "let a = packet::paint();"),
        (lib, ""),
        (lib, "use std::fs;"),
        (lib, "std::os::windows::fs::OpenOptionsExt"),
        (lib, "    /\u{2f} why"),
        (lib, "let a = 1; /\u{2f} why"),
        (lib, "\u{2014}"),
        ("crates/hid/src/lib.rs", ""),
    ] {
        assert!(
            !problems(path, &format!("{good}{more}")).is_empty(),
            "{more}"
        );
    }
    let windows = "crates/hid/src/win/a.rs";
    let block = "// SAFETY: it is there,\n    /\u{2f} and it stays.\n    unsafe { go() }\n";
    assert_eq!(
        problems(windows, &format!("{good}{block}")),
        ["crates/hid/src/win/a.rs makes a gate outside of a gate.rs"]
    );
    for more in [
        "// why\n",
        "let a = 1; /\u{2f} SAFETY: no",
        "// SAFETY: a\nlet a = 1;\n// b",
    ] {
        let text = format!("// {LICENSE}\n\n{more}");
        assert_eq!(problems(windows, &text).len(), 1, "{more}");
    }
    for path in [lib, "crates/hid/src/lib.rs", "crates/sim/src/lib.rs"] {
        let text = format!("// {LICENSE}\n\nunsafe {{ go() }}\n");
        assert_eq!(problems(path, &text).len(), 1, "{path}");
    }
    let real = format!("// {LICENSE}\n\nDevices::of_this_computer();\n");
    assert!(!problems("crates/family-x/tests/a.rs", &real).is_empty());
    assert!(problems("crates/hid/examples/a.rs", &real).is_empty());
    let border = format!("// {LICENSE}\n\nuse hid::border;\n");
    assert!(!problems(lib, &border).is_empty());
    assert!(problems("crates/sim/src/lib.rs", &border).is_empty());
    assert!(!problems(gate, "impl Gate for X {}").is_empty());
    let tries = format!("// {LICENSE}\n\nport.try_out(group);\n");
    assert!(problems("crates/tester/src/a.rs", &tries).is_empty());
    for path in [
        lib,
        gate,
        "crates/devices/src/main.rs",
        "crates/devices/src/session.rs",
        "crates/devices/tests/a.rs",
        "crates/hid/src/lease.rs",
        "crates/family-x/src/models.rs",
    ] {
        assert_eq!(problems(path, &tries).len(), 1, "{path}");
    }
    for (path, text) in [
        ("crates/tester/src/file.rs", "use std::fs::File;"),
        ("crates/tester/src/main.rs", "use std::process::ExitCode;"),
        ("crates/tester/src/main.rs", "Devices::of_this_computer();"),
    ] {
        let there = |text: &str| problems(path, &format!("// {LICENSE}\n\n{text}\n"));
        assert_eq!(there(text), Vec::<String>::new());
        assert!(!there("use std::net::TcpStream;").is_empty());
        assert!(!there("std::process::Command::new(a)").is_empty());
        let elsewhere = format!("// {LICENSE}\n\n{text}\n");
        assert_eq!(problems("crates/tester/src/run.rs", &elsewhere).len(), 1);
    }
    let looked = format!("// {LICENSE}\n\nlease.take_not_set_as_off();\n");
    assert!(problems("crates/tester/src/a.rs", &looked).is_empty());
    for path in [lib, "crates/devices/src/a.rs", "crates/hid/src/port.rs"] {
        assert_eq!(problems(path, &looked).len(), 1, "{path}");
    }
    let long = format!("{good}{}", "let a = 1;\n".repeat(MOST_LINES));
    assert!(!problems(gate, &long).is_empty());
}

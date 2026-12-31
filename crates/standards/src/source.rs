// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree;
use crate::words::{brings_in, grouped, has, makes_checks, of_the_tests, squeezed, unlocks};

const LICENSE: &str = "SPDX-License-Identifier: GPL-2.0-or-later";
const MOST_LINES: usize = 600;
const OPENS_A_DEVICE: &[&str] = &[
    "std::fs",
    "std::os",
    "std::net",
    "std::process",
    "extern\"",
    "unsafe",
];

const NOT_FROM_STD: &[&str] = &["fs", "net", "os", "process", "self"];
const UNDER_ANOTHER_NAME: &[&str] = &["std as ", "std::*", "Gate as "];
const TOOLS_OF_ITS_TESTS: &str = "#[path=\"../tests/common/mod.rs\"]";
const LOADS_OTHER_CODE: &[(&str, &[&str])] = &[
    ("include!", &[]),
    ("#[path=", &["crates/devices/tests/talk.rs"]),
];
const ALLOWS: &[&str] = &[
    "disallowed_methods",
    "disallowed_types",
    "clippy::all",
    "clippy::style",
    "warnings",
];
const MAY_ALLOW: &[&str] = &[
    "crates/devices/examples/pretend.rs",
    "crates/devices/tests/imports.rs",
    "crates/devices/tests/program.rs",
    "crates/hid/src/win/tests.rs",
    "crates/standards/src/source.rs",
    "crates/standards/src/tree.rs",
    "crates/tester/src/file.rs",
];

const FOR_REAL: &[&str] = &[
    "crates/devices/src/alone.rs",
    "crates/devices/src/lib.rs",
    "crates/devices/src/main.rs",
    "crates/hid/examples/list.rs",
    "crates/hid/src/lease.rs",
    "crates/hid/src/lib.rs",
    STARTS_THE_TESTER,
];
const ALWAYS_SAYS_NO: &str = "crates/hid/src/elsewhere.rs";
const MAKES_CHECKS: &str = "crates/family/src/models.rs";
const UNLOCKS: &str = "crates/family/src/session.rs";
const UNLOCKS_ON_PAPER: &str = "crates/tester/src/dry.rs";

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
            "crates/family/src/session.rs",
            "crates/family-razer/src/session_tests.rs",
        ],
    ),
    (
        "take_not_set_as_off",
        &["crates/hid/src/lease.rs", "crates/hid/tests/watch.rs"],
    ),
];
const NAMED_TESTS: &[(&str, &str)] = &[
    ("crates/devices/examples/pretend.rs", "std::fs"),
    ("crates/devices/tests/imports.rs", "std::fs"),
    ("crates/devices/tests/program.rs", "std::fs"),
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
    let family = path.starts_with("crates/family-");
    if has_a_comment(text, windows) {
        wrong("has a comment");
    }
    if text.lines().filter(|l| !l.trim().is_empty()).count() > MOST_LINES {
        wrong("is too long");
    }
    if path.ends_with("/build.rs") {
        wrong("runs at a build");
    }
    let code = squeezed(text);
    if ALLOWS.iter().any(|word| has(&code, word)) && !MAY_ALLOW.contains(&path) {
        wrong("allows what the lints forbid");
    }
    if path.starts_with("crates/standards/") {
        return found;
    }
    for word in UNDER_ANOTHER_NAME.iter().filter(|word| has(&code, word)) {
        wrong(&format!("has {word}"));
    }
    let loaded = if family && path.ends_with("/src/lib.rs") {
        code.replace(TOOLS_OF_ITS_TESTS, "")
    } else {
        code.clone()
    };
    for (word, known) in LOADS_OTHER_CODE {
        if loaded.contains(word) && !known.contains(&path) {
            wrong(&format!("has {word}"));
        }
    }
    for name in grouped(&code, "std").iter().filter(|_| !windows) {
        if NOT_FROM_STD.contains(&name.as_str()) {
            wrong(&format!("has std::{{{name}"));
        }
    }
    let allowed = MAY_SAY.iter().filter(|(known, _)| *known == path);
    let rest = allowed.fold(code.clone(), |code, (_, word)| code.replace(word, ""));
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
    let test = is_a_test(path);
    let tests = if test { &code } else { of_the_tests(&code) };
    let hid = path.starts_with("crates/hid/");
    let asks = |word: &str| tests.contains(word);
    let for_real = if FOR_REAL.contains(&path) {
        tests
    } else {
        &code
    };
    if for_real.contains("of_this_computer")
        || hid && path != ALWAYS_SAYS_NO && asks("ThisComputer")
        || windows
            && ["list()", "programs()", "lighting("]
                .iter()
                .any(|word| has(tests, word))
    {
        wrong("asks for the devices of this computer");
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
    let gate = family && path.ends_with("/src/gate.rs");
    if gate && (code.contains("packet::") || brings_in(&code, "packet")) {
        wrong("uses the packets it has to check");
    }
    if has(&code, "Gate for ") && !gate && !path.contains("/tests/") {
        wrong("makes a gate outside of a gate.rs");
    }
    let made = ["Family", "Guarded"].iter().any(|name| {
        has(&code, &format!("{name} for ")) || brings_in(&code, &format!("{name} as "))
    });
    let at_home = family && path.contains("/src/") || path.contains("/tests/");
    if made && !at_home {
        wrong("makes a family outside of a family crate");
    }
    if makes_checks(&code) && !(path == MAKES_CHECKS || hid || test) {
        wrong(&format!("makes checks outside of {MAKES_CHECKS}"));
    }
    let may = path == UNLOCKS || path == UNLOCKS_ON_PAPER;
    if unlocks(&code) && !(may || hid || test) {
        wrong(&format!("unlocks a device outside of {UNLOCKS}"));
    }
    found
}

fn is_a_test(path: &str) -> bool {
    path.contains("/tests/") || path.ends_with("_tests.rs") || path.ends_with("/tests.rs")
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
fn a_file_named_as_a_test_is_only_built_as_one() {
    let files = tree::files();
    let mut seen = 0;
    for file in files.iter().filter(|file| is_a_test(&file.path)) {
        let Some((folder, name)) = file.path.rsplit_once('/') else {
            continue;
        };
        if file.path.contains("/tests/") {
            continue;
        }
        let name = name.trim_end_matches(".rs");
        let line = format!("#[cfg(test)]mod {name};");
        let parents = ["lib.rs", "mod.rs"].map(|parent| format!("{folder}/{parent}"));
        let mut parents = files.iter().filter(|file| parents.contains(&file.path));
        assert!(
            parents.any(|parent| squeezed(&parent.text).contains(&line)),
            "{} isn't marked as a test",
            file.path
        );
        seen += 1;
    }
    assert!(seen >= 10, "{seen}");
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

fn found(path: &str, code: &str) -> Vec<String> {
    problems(path, &format!("// {LICENSE}\n\n{code}\n"))
}

#[test]
fn a_way_around_a_word_is_found_too() {
    for code in [
        "use std::{fs, io};",
        "use std::{io::{self, Write}, net};",
        "use std::{\n    io,\n    process::Command,\n};",
        "use ::std::{os::windows::fs::FileExt};",
        "use std::{self as s};",
        "use std :: fs;",
        "use std as s;",
        "use std::*;",
        "extern crate std as s;",
        "extern  \"C\" fn a();",
        "#[allow(clippy::disallowed_methods)]",
        "#![allow(\n    clippy::disallowed_types,\n)]",
        "#[cfg_attr(windows, expect(clippy::disallowed_methods))]",
        "#[allow(clippy::all)]",
        "#[allow(clippy::style)]",
        "#[allow(warnings)]",
        "include!(\"../../../more.rs\");",
        "include! { \"more.rs\" }",
        "#[path = \"../../../more.rs\"]\nmod more;",
        "impl hid::Gate for X {}",
        "impl<T> crate::Gate for X<T> {}",
        "impl Gate\n    for X {}",
        "use hid::Gate as Door;",
        "use hid::{Checks, Gate as Door};",
    ] {
        for path in ["crates/family-x/src/lib.rs", "crates/tester/src/run.rs"] {
            assert_eq!(found(path, code).len(), 1, "{path} {code}");
        }
    }
    for code in [
        "use std::{io, mem};",
        "use std::{collections::VecDeque, io::{self, fs_like}};",
        "#[allow(clippy::unwrap_used)]",
        "include_str!(\"a.txt\");",
        "impl From<A> for RazerGate {}",
        "impl hid::Guarded for X {}",
    ] {
        let path = "crates/family-x/src/lib.rs";
        assert_eq!(found(path, code), Vec::<String>::new(), "{code}");
    }
}

#[test]
fn a_brand_shares_the_tools_of_its_tests_with_its_own_lib_only() {
    let tools = "#[cfg(test)]\n#[path = \"../tests/common/mod.rs\"]\nmod common;";
    let lib = "crates/family-x/src/lib.rs";
    assert_eq!(found(lib, tools), Vec::<String>::new());
    for path in [
        "crates/family-x/src/gate.rs",
        "crates/hid/src/lib.rs",
        "crates/family/src/lib.rs",
    ] {
        assert_eq!(found(path, tools).len(), 1, "{path}");
    }
    let other = tools.replace("common/mod.rs", "gate.rs");
    assert_eq!(found(lib, &other).len(), 1);
}

#[test]
fn a_family_is_made_in_its_own_crate_only() {
    for code in [
        "impl Family for X {}",
        "impl model::Family for X {}",
        "impl hid::Guarded\n    for X {}",
        "impl<T> Guarded for X<T> {}",
        "use model::Family as Kind;",
        "use hid::{Checks, Guarded as Kept};",
    ] {
        for path in [
            "crates/tester/src/run.rs",
            "crates/devices/src/a.rs",
            "crates/hid/src/lease.rs",
            "crates/sim/src/a.rs",
            "crates/hid/examples/a.rs",
        ] {
            assert_eq!(found(path, code).len(), 1, "{path} {code}");
        }
    }
    for path in ["crates/family-x/src/a.rs", "crates/hid/tests/toy/mod.rs"] {
        for code in ["impl Family for X {}", "impl Guarded for X {}"] {
            assert_eq!(found(path, code), Vec::<String>::new(), "{path} {code}");
        }
    }
    let fine = "fn a(group: <G::Family as Family>::Group) {}";
    assert_eq!(found("crates/hid/src/port.rs", fine), Vec::<String>::new());
}

#[test]
fn a_gate_does_not_bring_in_the_packets_under_another_name() {
    let gate = "crates/family-x/src/gate.rs";
    for code in [
        "use crate::{packet as p, Frame};",
        "use crate::{\n    Frame,\n    packet,\n};",
        "use super::packet;",
    ] {
        assert_eq!(found(gate, code).len(), 1, "{code}");
    }
    let good = "use hid::{Gate, Packet};\nfn look(packet: &Packet) {}";
    assert_eq!(found(gate, good), Vec::<String>::new());
}

#[test]
fn checks_are_made_and_unlocked_in_a_few_places_only() {
    let (models, session) = (
        "crates/family/src/models.rs",
        "crates/family/src/session.rs",
    );
    let made = [
        "Checks::new(gate, model, usb)",
        "hid::Checks::<G, ReadOnly>::new(gate, model, usb)",
        "Checks\n    ::new(gate, model, usb)",
        "use hid::Checks as C;",
    ];
    let unlocked = [
        "port.unlock(\"1.3\")",
        "port\n    .unlock(\n        &firmware,\n    )",
        "Port::unlock(port, firmware)",
        "a.map(Port::unlock)",
    ];
    let tests = [
        "crates/family-x/tests/a.rs",
        "crates/family-x/src/gate_tests.rs",
        "crates/hid/src/port.rs",
    ];
    for (codes, home, other) in [(made, models, session), (unlocked, session, models)] {
        for code in codes {
            for good in tests.into_iter().chain([home]) {
                assert_eq!(found(good, code), Vec::<String>::new(), "{good} {code}");
            }
            for bad in [
                other,
                "crates/family-x/src/models.rs",
                "crates/family-x/src/session.rs",
                "crates/tester/src/run.rs",
                "crates/devices/src/a.rs",
                "crates/sim/src/a.rs",
            ] {
                assert_eq!(found(bad, code).len(), 1, "{bad} {code}");
            }
        }
    }
    for fine in ["session.unlock()", "let checks = checks(usb);"] {
        let path = "crates/tester/src/run.rs";
        assert_eq!(found(path, fine), Vec::<String>::new());
    }
}

#[test]
fn no_test_in_a_source_file_asks_for_the_real_devices() {
    let test = |code: &str| {
        format!(
            "fn a() {{}}\n\n#[cfg(test)]\nmod tests {{\n    #[test]\n    fn b() {{ {code} }}\n}}"
        )
    };
    for (path, code) in [
        ("crates/hid/src/lease.rs", "Devices::of_this_computer();"),
        ("crates/hid/src/lease.rs", "ThisComputer.list();"),
        ("crates/hid/src/watch.rs", "ThisComputer.programs();"),
        ("crates/hid/src/win/list.rs", "super::list();"),
        ("crates/hid/src/win/programs.rs", "programs();"),
        ("crates/hid/src/win/lighting.rs", "lighting(None);"),
        ("crates/tester/src/main.rs", "Devices::of_this_computer();"),
        ("crates/devices/src/alone.rs", "of_this_computer();"),
    ] {
        assert_eq!(found(path, &test(code)).len(), 1, "{path} {code}");
    }
    let whole = "use super::ThisComputer;";
    assert_eq!(found("crates/hid/src/win/tests.rs", whole).len(), 1);
    for path in [
        "crates/family-x/src/lib.rs",
        "crates/devices/src/router.rs",
        "crates/devices/examples/pretend.rs",
        "crates/devices/tests/a.rs",
        "crates/hid/src/port.rs",
        "crates/hid/examples/other.rs",
        "crates/hid/tests/a.rs",
    ] {
        let real = "Devices::of_this_computer();";
        assert_eq!(found(path, real).len(), 1, "{path}");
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
    assert!(problems("crates/hid/examples/list.rs", &real).is_empty());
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

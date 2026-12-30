// SPDX-License-Identifier: GPL-2.0-or-later

use std::env;
use std::fs;
use std::path::PathBuf;

use crate::{manifest, tree};

const ALLOWED: &[(&str, &str)] = &[
    ("itoa", "1.0.19"),
    ("memchr", "2.8.4"),
    ("proc-macro2", "1.0.107"),
    ("quote", "1.0.47"),
    ("serde", "1.0.230"),
    ("serde_core", "1.0.230"),
    ("serde_derive", "1.0.230"),
    ("serde_json", "1.0.157"),
    ("serde_spanned", "1.1.3"),
    ("syn", "3.0.10"),
    ("toml", "1.2.3+spec-1.1.0"),
    ("toml_datetime", "1.1.3+spec-1.1.0"),
    ("toml_parser", "1.1.7+spec-1.1.0"),
    ("unicode-ident", "1.0.27"),
    ("windows-link", "0.101.0"),
    ("windows-sys", "0.101.0"),
    ("winnow", "1.0.5"),
    ("zmij", "1.0.23"),
];
const WITH_A_BUILD_SCRIPT: &[&str] = &[
    "proc-macro2",
    "quote",
    "serde",
    "serde_core",
    "serde_json",
    "zmij",
];
const ONLY_FOR_WINDOWS: &[&str] = &["windows-link", "windows-sys"];
const CRATES_IO: &str = "registry+https://github.com/rust-lang/crates.io-index";

fn problems(lock: &str) -> Vec<String> {
    let mut found = Vec::new();
    let mut seen = Vec::new();
    for package in lock.split("[[package]]").skip(1) {
        let (name, version) = (value(package, "name"), value(package, "version"));
        match value(package, "source") {
            "" if manifest::is_ours(name) => {}
            CRATES_IO if ALLOWED.contains(&(name, version)) => seen.push(name),
            source => found.push(format!("{name} {version} isn't allowed: {source:?}")),
        }
    }
    for (name, version) in ALLOWED.iter().filter(|(name, _)| !seen.contains(name)) {
        found.push(format!("{name} {version} is allowed, but nothing uses it"));
    }
    found
}

fn value<'a>(package: &'a str, key: &str) -> &'a str {
    let start = format!("{key} = \"");
    let found = package.lines().find_map(|line| line.strip_prefix(&start));
    found.map_or("", |rest| rest.trim_end_matches('"'))
}

fn loose_versions(manifest: &str) -> Vec<&str> {
    let good = |line: &str| {
        let line = without_comment(line);
        line.is_empty() || line.contains("{ path = \"crates/") || line.contains("version = \"=")
    };
    let sections = manifest.split("\n[");
    let tables = sections.clone().flat_map(|section| section.lines().take(1));
    let tables = tables.filter(|name| name.starts_with("workspace.dependencies."));
    sections
        .filter_map(|section| section.strip_prefix("workspace.dependencies]\n"))
        .flat_map(str::lines)
        .filter(|line| !good(line))
        .chain(tables)
        .collect()
}

fn without_comment(line: &str) -> &str {
    let mut quoted = false;
    let end = line.find(|c| {
        quoted ^= c == '"';
        c == '#' && !quoted
    });
    line[..end.unwrap_or(line.len())].trim()
}

fn source_of(name: &str, version: &str) -> PathBuf {
    let cargo = env::var_os("CARGO_HOME").map(PathBuf::from);
    let home = cargo.unwrap_or_else(|| env::home_dir().unwrap().join(".cargo"));
    let registries = fs::read_dir(home.join("registry/src")).unwrap();
    registries
        .map(|entry| entry.unwrap().path().join(format!("{name}-{version}")))
        .find(|folder| folder.is_dir())
        .unwrap_or_else(|| panic!("the source of {name} {version} isn't on this computer"))
}

fn runs_at_a_build(manifest: &str, has_the_file: bool) -> bool {
    let package = manifest.split("\n[").find(|s| s.contains("package]\n"));
    let mut lines = package.unwrap_or("").lines();
    let build = lines.find_map(|line| line.strip_prefix("build = "));
    build.map_or(has_the_file, |build| build != "false")
}

#[test]
fn only_the_allowed_crates_come_in() {
    let lock = tree::text(&tree::root().join("Cargo.lock"));
    assert_eq!(problems(&lock), Vec::<String>::new());
}

#[test]
fn only_the_allowed_crates_run_something_at_a_build() {
    let running: Vec<&str> = ALLOWED
        .iter()
        .filter(|(name, _)| cfg!(windows) || !ONLY_FOR_WINDOWS.contains(name))
        .filter(|(name, version)| {
            let folder = source_of(name, version);
            let manifest = tree::text(&folder.join("Cargo.toml"));
            runs_at_a_build(&manifest, folder.join("build.rs").is_file())
        })
        .map(|(name, _)| *name)
        .collect();
    assert_eq!(running, WITH_A_BUILD_SCRIPT);
}

#[test]
fn outside_crates_have_an_exact_version() {
    let manifest = tree::text(&tree::root().join("Cargo.toml"));
    assert!(manifest.contains("\n[workspace.dependencies]\n"));
    assert_eq!(loose_versions(&manifest), Vec::<&str>::new());
}

#[test]
fn deny_toml_allows_the_same_crates() {
    let deny = tree::text(&tree::root().join("deny.toml"));
    let list = |start: &str| -> Vec<String> {
        let (_, rest) = deny.split_once(start).unwrap();
        let (list, _) = rest.split_once("\n]").unwrap();
        let lines = list.lines().filter_map(|l| l.split('"').nth(1));
        lines.map(str::to_string).collect()
    };
    let exact = |(name, version): &(&str, &str)| {
        let number = version.split('+').next().unwrap();
        format!("{name}@={number}")
    };
    let outside: Vec<String> = ALLOWED.iter().map(exact).collect();
    let (mut ours, rest): (Vec<String>, Vec<String>) = list("\nallow = [\n")
        .into_iter()
        .partition(|name| manifest::is_ours(name));
    assert_eq!(rest, outside);
    let mut known: Vec<&str> = manifest::MAY_USE.iter().map(|(name, _)| *name).collect();
    ours.sort_unstable();
    known.sort_unstable();
    assert_eq!(ours, known);
    assert_eq!(list("\nallow-build-scripts = [\n"), WITH_A_BUILD_SCRIPT);
}

#[test]
fn a_mistake_in_the_lock_is_found() {
    let package = |name: &str, version: &str, source: &str| {
        format!("[[package]]\nname = \"{name}\"\nversion = \"{version}\"\nsource = \"{source}\"\n")
    };
    let good: String = ALLOWED
        .iter()
        .map(|(name, version)| package(name, version, CRATES_IO))
        .chain(["[[package]]\nname = \"model\"\nversion = \"0.0.0\"\n".into()])
        .collect();
    assert_eq!(problems(&good), Vec::<String>::new());
    for more in [
        package("libc", "1.0.0", CRATES_IO),
        package("serde", "1.0.231", CRATES_IO),
        package("serde", "1.0.230", "git+https://github.com/serde-rs/serde"),
        package("model", "0.0.0", CRATES_IO),
        "[[package]]\nname = \"serde\"\nversion = \"1.0.230\"\n".into(),
    ] {
        assert_eq!(problems(&format!("{good}{more}")).len(), 1, "{more}");
    }
    let without_winnow = good.replace("\"winnow\"", "\"model\"");
    assert_eq!(problems(&without_winnow).len(), 2);
}

#[test]
fn a_loose_version_is_found() {
    let with = |line: &str| format!("[a]\nb = 1\n[workspace.dependencies]\n{line}\n\n[c]\nd = 1\n");
    for good in [
        "model = { path = \"crates/model\" }",
        "a = { version = \"=1.2.3\" }",
    ] {
        assert!(loose_versions(&with(good)).is_empty(), "{good}");
    }
    for bad in [
        "a = \"1.2.3\"",
        "a = { version = \"1.2.3\" }",
        "a = { git = \"b\" }",
        "a = { version = \"1.2.3\" } # version = \"=1\"",
        "a = \"1\" # { path = \"crates/a\" }",
    ] {
        assert_eq!(loose_versions(&with(bad)), [bad]);
    }
    let table = "[workspace.dependencies]\n[workspace.dependencies.a]\nversion = \"1\"\n";
    assert_eq!(loose_versions(&format!("[b]\n{table}")).len(), 1);
}

#[test]
fn a_build_script_is_found() {
    let package = |build: &str| format!("# text\n[package]\nname = \"a\"\n{build}\n[lib]\n");
    assert!(runs_at_a_build(&package("build = \"other.rs\""), false));
    assert!(runs_at_a_build(&package(""), true));
    assert!(!runs_at_a_build(&package("build = false"), true));
    assert!(!runs_at_a_build(&package(""), false));
}

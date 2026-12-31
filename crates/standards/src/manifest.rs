// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree;

const BRAND: &str = "family-*";

const MAY_USE: &[(&str, &[&str])] = &[
    ("model", &["serde", "toml"]),
    ("hid", &["model"]),
    ("sim", &["hid", "model"]),
    ("family", &["hid", "model", "serde"]),
    (BRAND, &["family", "hid", "model", "serde"]),
    ("tester", &["family", BRAND, "hid", "model"]),
    (
        "devices",
        &["family", BRAND, "hid", "model", "serde_json", "wire"],
    ),
    ("standards", &[BRAND, "hid"]),
    ("wire", &["serde", "serde_json"]),
];

const LINTS: &str = "[lints]\nworkspace = true\n";
const ONLY_IN_TESTS: &[&str] = &["sim"];
const ONLY_TESTS: &str = "standards";
const WITH_WINDOWS: &str = "hid";
const FOR_WINDOWS: &[(&str, &str)] = &[
    (
        "[target.'cfg(windows)'.dependencies]",
        "windows-sys = { workspace = true, features = [\"Win32_Devices_Properties\"] }",
    ),
    (
        "[target.'cfg(windows)'.dev-dependencies]",
        "windows-sys = { workspace = true, features = [\"Win32_System_Pipes\"] }",
    ),
];

fn is_one(known: &str, name: &str) -> bool {
    known == name || known == BRAND && name.starts_with("family-")
}

pub fn is_ours(name: &str) -> bool {
    MAY_USE.iter().any(|(known, _)| is_one(known, name))
}

pub fn ours() -> Vec<String> {
    let files = tree::files();
    let names =
        files
            .iter()
            .filter_map(|file| match file.path.split('/').collect::<Vec<_>>()[..] {
                ["crates", name, "Cargo.toml"] => Some(name.to_string()),
                _ => None,
            });
    names.collect()
}

fn problems(name: &str, manifest: &str) -> Vec<String> {
    let mut found = Vec::new();
    let Some((_, allowed)) = MAY_USE.iter().find(|(known, _)| is_one(known, name)) else {
        return vec![format!("{name} has no line in MAY_USE")];
    };
    let mut section = "";
    let mut lints = false;
    for line in manifest.lines().map(str::trim) {
        if line.starts_with('[') {
            section = line;
        } else if section.is_empty() && !line.is_empty() && !line.starts_with('#') {
            found.push(format!(
                "{name} has a line before its first section: {line}"
            ));
        } else if section == "[package]" && line.starts_with("build") {
            found.push(format!("{name} runs something at a build: {line}"));
        } else if section == "[lints]" {
            lints |= line == "workspace = true";
        } else if name == WITH_WINDOWS && section == "[lints.rust]" {
            lints |= line == "unsafe_code = \"deny\"";
        } else if name == WITH_WINDOWS && FOR_WINDOWS.contains(&(section, line)) {
            continue;
        } else if section.contains("dependencies") && !line.is_empty() {
            let used = line.strip_suffix(".workspace = true");
            let may = match section {
                "[dev-dependencies]" if name == ONLY_TESTS => allowed,
                "[dependencies]" if name != ONLY_TESTS => allowed,
                "[dev-dependencies]" => ONLY_IN_TESTS,
                _ => &[],
            };
            if !used.is_some_and(|used| may.iter().any(|known| is_one(known, used))) {
                found.push(format!("{name} may not use: {section} {line}"));
            }
        }
        let for_windows =
            name == WITH_WINDOWS && FOR_WINDOWS.iter().any(|(known, _)| *known == section);
        if section.starts_with("[dependencies.") || section.starts_with("[target") && !for_windows {
            found.push(format!("{name} has {section}"));
        }
    }
    if !lints {
        found.push(format!("{name} doesn't take the lints of the workspace"));
    }
    found
}

#[test]
fn every_crate_uses_only_what_is_below_it() {
    let mut seen: Vec<&str> = Vec::new();
    let files = tree::files();
    for file in &files {
        let parts: Vec<&str> = file.path.split('/').collect();
        if let ["crates", name, "Cargo.toml"] = parts[..] {
            assert_eq!(problems(name, &file.text), Vec::<String>::new());
            seen.extend(
                MAY_USE
                    .iter()
                    .map(|(known, _)| *known)
                    .find(|known| is_one(known, name)),
            );
        }
    }
    assert!(
        MAY_USE.iter().all(|(known, _)| seen.contains(known)),
        "{seen:?}"
    );
}

#[test]
fn the_workspace_forbids_unsafe_code() {
    let manifest = tree::text(&tree::root().join("Cargo.toml"));
    assert!(manifest.contains("[workspace.lints.rust]\nunsafe_code = \"forbid\"\n"));
}

#[test]
fn hid_has_the_same_lints_but_for_unsafe_code() {
    let root = tree::root();
    let workspace = tree::text(&root.join("Cargo.toml"));
    let hid = tree::text(&root.join("crates/hid/Cargo.toml"));
    assert_eq!(
        section(&hid, "[lints.clippy]"),
        section(&workspace, "[workspace.lints.clippy]")
    );
    assert_eq!(section(&hid, "[lints.rust]"), ["unsafe_code = \"deny\""]);
}

fn section<'a>(manifest: &'a str, name: &str) -> Vec<&'a str> {
    let lines = manifest.lines().skip_while(|line| *line != name).skip(1);
    lines
        .take_while(|line| !line.starts_with('['))
        .filter(|line| !line.is_empty())
        .collect()
}

#[test]
fn a_mistake_in_a_manifest_is_found() {
    let lints = LINTS;
    let sim = "sim.workspace = true\n";
    assert!(problems("model", lints).is_empty());
    let for_tests = format!("[dev-dependencies]\n{sim}{lints}");
    assert!(problems("family-razer", &for_tests).is_empty());
    let all_tests = format!("[dev-dependencies]\nhid.workspace = true\n{lints}");
    assert!(problems("standards", &all_tests).is_empty());
    for (name, manifest) in [
        ("model", String::new()),
        ("other", lints.to_string()),
        (
            "model",
            format!("[dependencies]\nhid.workspace = true\n{lints}"),
        ),
        ("hid", format!("[dependencies]\nserde = \"1\"\n{lints}")),
        (
            "sim",
            format!("[target.'cfg(windows)'.dependencies]\nwindows-sys.workspace = true\n{lints}"),
        ),
        (
            "model",
            "[lints.rust]\nunsafe_code = \"deny\"\n[lints.clippy]\n".into(),
        ),
        ("family-razer", format!("[dependencies]\n{sim}{lints}")),
        (
            "family-razer",
            format!("[dev-dependencies]\ntoml.workspace = true\n{lints}"),
        ),
        ("hid", format!("[build-dependencies]\n{sim}{lints}")),
        (
            "standards",
            format!("[dependencies]\nhid.workspace = true\n{lints}"),
        ),
        ("standards", format!("[dev-dependencies]\n{sim}{lints}")),
        (
            "hid",
            format!("[build-dependencies]\nmodel.workspace = true\n{lints}"),
        ),
        (
            "hid",
            format!("[dependencies.serde]\nversion = \"1\"\n{lints}"),
        ),
        (
            "family-razer",
            format!("dependencies.sim.workspace = true\n[package]\n{lints}"),
        ),
        ("model", format!("[package]\nbuild = \"more.rs\"\n{lints}")),
    ] {
        assert!(!problems(name, &manifest).is_empty(), "{manifest}");
    }
}

#[test]
fn every_brand_may_use_the_same() {
    let with = |used: &str| format!("[dependencies]\n{used}.workspace = true\n{LINTS}");
    for used in ["family", "hid", "model", "serde"] {
        assert!(problems("family-x", &with(used)).is_empty(), "{used}");
    }
    for used in ["family-razer", "sim", "toml"] {
        assert_eq!(problems("family-x", &with(used)).len(), 1, "{used}");
    }
    assert!(is_ours("family-x") && is_ours("family") && !is_ours("familiar"));
}

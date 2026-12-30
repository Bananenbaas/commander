// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree;

const MAY_USE: &[(&str, &[&str])] = &[
    ("model", &[]),
    ("hid", &["model"]),
    ("family-razer", &["hid", "model"]),
    ("standards", &[]),
];

fn problems(name: &str, manifest: &str) -> Vec<String> {
    let mut found = Vec::new();
    let Some((_, allowed)) = MAY_USE.iter().find(|(known, _)| *known == name) else {
        return vec![format!("{name} has no line in MAY_USE")];
    };
    let mut section = "";
    let mut lints = false;
    for line in manifest.lines().map(str::trim) {
        if line.starts_with('[') {
            section = line;
        } else if section == "[lints]" {
            lints |= line == "workspace = true";
        } else if section.contains("dependencies") && !line.is_empty() {
            let used = line.strip_suffix(".workspace = true");
            if !used.is_some_and(|used| section == "[dependencies]" && allowed.contains(&used)) {
                found.push(format!("{name} may not use: {section} {line}"));
            }
        }
        if section.starts_with("[dependencies.") || section.starts_with("[target") {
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
    let mut seen = 0;
    for file in tree::files() {
        let parts: Vec<&str> = file.path.split('/').collect();
        if let ["crates", name, "Cargo.toml"] = parts[..] {
            assert_eq!(problems(name, &file.text), Vec::<String>::new());
            seen += 1;
        }
    }
    assert_eq!(seen, MAY_USE.len());
}

#[test]
fn there_are_no_outside_crates() {
    let lock = tree::text(&tree::root().join("Cargo.lock"));
    let outside: Vec<&str> = lock.lines().filter(|l| l.starts_with("source")).collect();
    assert_eq!(outside, Vec::<&str>::new());
    assert_eq!(lock.matches("[[package]]").count(), MAY_USE.len());
}

#[test]
fn the_workspace_forbids_unsafe_code() {
    let manifest = tree::text(&tree::root().join("Cargo.toml"));
    assert!(manifest.contains("[workspace.lints.rust]\nunsafe_code = \"forbid\"\n"));
}

#[test]
fn a_mistake_in_a_manifest_is_found() {
    let lints = "[lints]\nworkspace = true\n";
    assert!(problems("model", lints).is_empty());
    for (name, manifest) in [
        ("model", String::new()),
        ("other", lints.to_string()),
        (
            "model",
            format!("[dependencies]\nhid.workspace = true\n{lints}"),
        ),
        ("hid", format!("[dependencies]\nserde = \"1\"\n{lints}")),
        (
            "hid",
            format!("[build-dependencies]\nmodel.workspace = true\n{lints}"),
        ),
        (
            "hid",
            format!("[dependencies.serde]\nversion = \"1\"\n{lints}"),
        ),
    ] {
        assert!(!problems(name, &manifest).is_empty(), "{manifest}");
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree::{self, File};
use crate::words::squeezed;

const VENDOR: &str = "VENDOR:";

fn number(value: &str) -> Option<u16> {
    let digits = value.strip_prefix("u16=")?.replace('_', "");
    match digits.strip_prefix("0x") {
        Some(hex) => u16::from_str_radix(hex, 16).ok(),
        None => digits.parse().ok(),
    }
}

fn problems(files: &[File]) -> Vec<String> {
    let mut found = Vec::new();
    let mut taken: Vec<(u16, &str)> = Vec::new();
    for file in files {
        if !file.path.starts_with("crates/family-") || !file.path.contains("/src/") {
            continue;
        }
        let code = squeezed(&file.text);
        for (at, _) in code.match_indices(VENDOR) {
            let value = code[at + VENDOR.len()..].split(';').next();
            let Some(vendor) = value.and_then(number) else {
                found.push(format!("{} has a VENDOR that isn't a number", file.path));
                continue;
            };
            if let Some((_, other)) = taken.iter().find(|(known, _)| *known == vendor) {
                let path = &file.path;
                found.push(format!(
                    "{path} has vendor {vendor:04x}, and so has {other}"
                ));
            }
            taken.push((vendor, &file.path));
        }
    }
    found
}

fn file(path: &str, text: &str) -> File {
    File {
        path: path.into(),
        text: text.into(),
    }
}

#[test]
fn a_vendor_belongs_to_one_family() {
    let mut files = tree::files();
    assert_eq!(problems(&files), Vec::<String>::new());
    files.push(file(
        "crates/family-x/src/family.rs",
        "const VENDOR: u16 = 0x1532;",
    ));
    assert_eq!(problems(&files).len(), 1);
}

#[test]
fn a_vendor_is_known_however_it_is_written() {
    for (path, text, count) in [
        ("crates/family-x/src/a.rs", "const VENDOR: u16 = 5426;", 1),
        (
            "crates/family-x/src/a.rs",
            "const VENDOR: u16 = 0x15_32;",
            1,
        ),
        (
            "crates/family-razer/src/a.rs",
            "const VENDOR: u16 = 0x1532;",
            1,
        ),
        ("crates/family-x/src/a.rs", "const VENDOR: u16 = OTHER;", 1),
        ("crates/family-x/src/a.rs", "const VENDOR: u16 = 0x046d;", 0),
        (
            "crates/hid/tests/toy/mod.rs",
            "const VENDOR: u16 = 0x1532;",
            0,
        ),
    ] {
        let first = "const VENDOR: u16 = 0x1532;";
        let files = [
            file("crates/family-razer/src/family.rs", first),
            file(path, text),
        ];
        assert_eq!(problems(&files).len(), count, "{path} {text}");
    }
}

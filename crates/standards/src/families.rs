// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree::{self, File};
use crate::words::squeezed;

const VENDOR: &str = "VENDOR:";
const OF_THE_G703: [&str; 2] = ["c090", "c539"];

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

fn names_what_go_keeps(files: &[File]) -> Vec<&str> {
    let may_not = |file: &&File| {
        let text = file.text.to_lowercase().replace('_', "");
        let about = file.path.ends_with(".toml") || file.path.contains("logitech");
        about && OF_THE_G703.iter().any(|number| text.contains(number))
    };
    let found = files.iter().filter(may_not);
    found.map(|file| file.path.as_str()).collect()
}

#[test]
fn no_model_and_no_code_of_logitech_names_the_g703_or_its_receiver() {
    assert_eq!(names_what_go_keeps(&tree::files()), Vec::<&str>::new());
    let bad = [
        file("crates/family-x/models/a.toml", "usb = [\"046d:c090\"]"),
        file("crates/hid/src/makers/logitech.rs", "0xC5_39"),
    ];
    assert_eq!(names_what_go_keeps(&bad).len(), 2);
    let good = [
        file("crates/family-x/models/a.toml", "usb = [\"046d:c099\"]"),
        file("crates/hid/src/win/list.rs", "PID_C539"),
    ];
    assert_eq!(names_what_go_keeps(&good), Vec::<&str>::new());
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

// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree::{self, File};

fn left_out(files: &[File]) -> Vec<String> {
    let mut found = Vec::new();
    for file in files {
        let parts: Vec<&str> = file.path.split('/').collect();
        let ["crates", family, "models", name] = parts[..] else {
            continue;
        };
        let list = format!("crates/{family}/src/models.rs");
        let name = name.strip_suffix(".toml").unwrap_or(name);
        let line = format!("\"{name}\"");
        let there = |other: &File| other.path == list && other.text.contains(&line);
        if !files.iter().any(there) {
            found.push(format!(
                "{} isn't used yet: add {line} to {list}",
                file.path
            ));
        }
    }
    found
}

#[test]
fn every_model_file_is_built_in() {
    assert_eq!(left_out(&tree::files()), Vec::<String>::new());
}

#[test]
fn a_model_file_that_was_left_out_is_found() {
    let file = |path: &str, text: &str| File {
        path: path.into(),
        text: text.into(),
    };
    let files = [
        file("crates/family-x/src/models.rs", "files![\"1234-0001\"]"),
        file("crates/family-y/src/models.rs", "files![\"1234-0002\"]"),
        file("crates/family-x/models/1234-0001.toml", ""),
        file("crates/family-x/models/1234-0002.toml", ""),
    ];
    assert_eq!(
        left_out(&files),
        [
            "crates/family-x/models/1234-0002.toml isn't used yet: add \"1234-0002\" to \
             crates/family-x/src/models.rs"
        ]
    );
}

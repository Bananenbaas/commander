// SPDX-License-Identifier: GPL-2.0-or-later

use crate::tree::{self, File};
use crate::words::squeezed;

const FILES: &str = "const FILES:&[(&str,&str)]=files![";

fn left_out(files: &[File]) -> Vec<String> {
    let mut found = Vec::new();
    for file in files {
        let parts: Vec<&str> = file.path.split('/').collect();
        let ["crates", family, "models", name] = parts[..] else {
            continue;
        };
        let list = format!("crates/{family}/src/models.rs");
        let entries = |text: &str| -> Vec<String> {
            let code = squeezed(text);
            let (_, rest) = code.split_once(FILES).unwrap_or_default();
            let (names, _) = rest.split_once(']').unwrap_or_default();
            names.split(',').map(str::to_string).collect()
        };
        let name = name.strip_suffix(".toml").unwrap_or(name);
        let line = format!("\"{name}\"");
        let there = |other: &File| other.path == list && entries(&other.text).contains(&line);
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
fn a_name_that_stands_elsewhere_is_no_entry() {
    let model = || File {
        path: "crates/family-x/models/1234-0001.toml".into(),
        text: String::new(),
    };
    for list in [
        "const OLD: &str = \"1234-0001\";\nconst FILES: &[(&str, &str)] = files![\"1234-0002\"];",
        "const FILES: &[(&str, &str)] = files![\"1234-00011\", \"x1234-0001\"];",
        "const OLD: &[(&str, &str)] = files![\"1234-0001\"];\nconst FILES: &[(&str, &str)] = &[];",
        "fn files() {}",
    ] {
        let list = File {
            path: "crates/family-x/src/models.rs".into(),
            text: list.into(),
        };
        assert_eq!(left_out(&[list, model()]).len(), 1);
    }
}

#[test]
fn a_model_file_that_was_left_out_is_found() {
    let file = |path: &str, text: &str| File {
        path: path.into(),
        text: text.into(),
    };
    let files = [
        file(
            "crates/family-x/src/models.rs",
            "const FILES: &[(&str, &str)] = files![\n    \"1234-0003\",\n    \"1234-0001\",\n];",
        ),
        file(
            "crates/family-y/src/models.rs",
            "const FILES: &[(&str, &str)] = files![\"1234-0002\"];",
        ),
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

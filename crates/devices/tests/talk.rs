// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;
#[path = "../../wire/tests/common/mod.rs"]
mod file;

use common::{Go, without_devices};
use devices::Ended;
use serde_json::{Value, json};

fn without_detail(mut line: Value) -> Value {
    if line["error"].is_object() {
        assert_ne!(line["error"]["detail"], "");
        line["error"]["detail"] = json!("");
    }
    line
}

fn word(ended: &Ended) -> &'static str {
    match ended {
        Ended::Stopped => "stopped",
        Ended::Closed => "closed",
        Ended::TooLong => "too_long",
        Ended::Failed(_) => "failed",
    }
}

#[test]
fn the_program_keeps_to_the_cases() {
    for case in file::cases(include_str!("../../wire/cases/talk.jsonl")) {
        let name = file::name(&case);
        let mut go = Go::with(without_devices());
        for step in case["steps"].as_array().unwrap() {
            if step["go"].is_object() {
                go.say(step["go"].to_string().as_bytes());
            } else if step["go_text"].is_array() {
                go.say(&file::bytes(&step["go_text"]));
            } else {
                assert_eq!(without_detail(go.hears()), step["rust"], "{name}");
            }
        }
        if case["ends"] == "closed" {
            go.close();
        }
        assert_eq!(word(&go.ended()), case["ends"], "{name}");
        go.hears_nothing_more();
    }
}

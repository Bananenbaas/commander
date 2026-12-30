// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use common::{bytes, cases, name, result_fits, side};
use serde_json::Value;
use wire::Message;

fn judged(case: &Value) -> [Value; 4] {
    match wire::read(&bytes(&case["text"]), side(case)) {
        Err(wrong) => [
            wrong.fail.code.word().into(),
            wrong.id.map(|id| id.get()).into(),
            wrong.is_error.into(),
            false.into(),
        ],
        Ok(message) => {
            let misfit = match (&message, case["to"].as_str()) {
                (Message::Answer(answer), Some(to)) => {
                    answer.result.is_ok() && !result_fits(answer, to)
                }
                _ => false,
            };
            [Value::Null, Value::Null, false.into(), misfit.into()]
        }
    }
}

fn wanted(case: &Value) -> [Value; 4] {
    let flag = |key: &str| Value::from(case[key] == true);
    [
        case["code"].clone(),
        case["id"].clone(),
        flag("unanswered"),
        flag("misfit"),
    ]
}

#[test]
fn odd_lines_are_read_as_go_reads_them() {
    let all = cases(include_str!("../cases/odd.jsonl"));
    let wrong: Vec<String> = all
        .iter()
        .filter(|case| judged(case) != wanted(case))
        .map(|case| format!("{}: {:?}\n{}", name(case), judged(case), case))
        .collect();
    assert!(
        wrong.is_empty(),
        "{} of {} differ\n{}",
        wrong.len(),
        all.len(),
        wrong.join("\n")
    );
}

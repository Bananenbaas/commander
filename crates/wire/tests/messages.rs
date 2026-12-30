// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use common::{bytes, cases, name};
use serde_json::Value;
use wire::{Alive, CallName, Down, Message, Nothing, Saved, Side, Welcome, limits};

fn side(case: &Value) -> Side {
    match case["from"].as_str() {
        Some("go") => Side::Go,
        Some("rust") => Side::Rust,
        other => panic!("{other:?}"),
    }
}

fn result_fits(answer: &wire::Answer, to: &str) -> bool {
    match CallName::parse(to).unwrap() {
        CallName::Hello => answer.read::<Welcome>().is_ok(),
        CallName::Ping => answer.read::<Alive>().is_ok(),
        CallName::Save => answer.read::<Saved>().is_ok(),
        CallName::Down => answer.read::<Down>().is_ok(),
        CallName::Stop
        | CallName::Sleep
        | CallName::Wake
        | CallName::DevicesChanged
        | CallName::Use
        | CallName::Release
        | CallName::Apply
        | CallName::Picture
        | CallName::Read
        | CallName::Pause
        | CallName::Resume
        | CallName::Blob
        | CallName::Keep => answer.read::<Nothing>().is_ok(),
    }
}

#[test]
fn a_good_line_comes_out_as_it_went_in() {
    for case in cases(include_str!("../cases/good.jsonl")) {
        let line = case["line"].to_string();
        let message = wire::read(line.as_bytes(), side(&case));
        let message = message.unwrap_or_else(|wrong| panic!("{}: {wrong:?}", name(&case)));
        let written = message.write().unwrap();
        assert_eq!(written.last(), Some(&b'\n'));
        let back: Value = serde_json::from_slice(&written).unwrap();
        assert_eq!(back, case["line"], "{}", name(&case));
        if let (Message::Answer(answer), Some(to)) = (&message, case["to"].as_str()) {
            let is_an_error = answer.result.is_err();
            assert!(is_an_error || result_fits(answer, to), "{}", name(&case));
        }
    }
}

#[test]
fn a_wrong_line_is_refused_with_its_code_and_its_number() {
    for case in cases(include_str!("../cases/wrong.jsonl")) {
        let line = bytes(&case["text"]);
        assert!(line.len() <= limits::LINE, "{}", name(&case));
        let wrong = wire::read(&line, side(&case)).expect_err(name(&case));
        let id = wrong.id.map(|id| id.get());
        assert_eq!(wrong.fail.code.word(), case["code"], "{}", name(&case));
        assert_eq!(id, case["id"].as_u64(), "{}", name(&case));
        assert!(!wrong.fail.detail.is_empty(), "{}", name(&case));
        assert!(wrong.fail.detail.len() <= 300, "{}", name(&case));
    }
}

#[test]
fn a_wrong_line_that_was_cut_anywhere_never_crashes() {
    let good = br##"{"id":9,"call":"apply","unit":"u3","gen":2,"within":1,"args":{"rev":7,"parts":[{"part":"lighting","zones":[{"id":"\u00e9","effect":"color","colors":["#ff8800"],"brightness":80}]}]}}"##;
    assert!(wire::read(good, Side::Go).is_ok());
    for end in 0..good.len() {
        assert!(wire::read(&good[..end], Side::Go).is_err(), "{end}");
    }
    for at in 0..good.len() {
        for byte in [0, b'"', b'{', b'[', b'9', 0xff] {
            let mut changed = good.to_vec();
            changed[at] = byte;
            let _ = wire::read(&changed, Side::Go);
        }
    }
}

#[test]
fn an_answer_with_another_result_does_not_fit() {
    let line = br#"{"id":1,"result":{"units":3,"critical_ms":0,"more":1}}"#;
    let Ok(Message::Answer(answer)) = wire::read(line, Side::Rust) else {
        panic!("no answer");
    };
    assert!(answer.read::<Alive>().is_err());
}

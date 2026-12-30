// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::unwrap_used, clippy::indexing_slicing)]

use serde_json::Value;
use wire::{Alive, CallName, Down, Nothing, Saved, Side, Welcome};

pub fn cases(file: &str) -> Vec<Value> {
    let mut lines = file.lines();
    assert!(lines.next().unwrap().starts_with("{\"license\":"));
    let cases: Vec<Value> = lines.map(|l| serde_json::from_str(l).unwrap()).collect();
    assert!(!cases.is_empty());
    cases
}

pub fn name(case: &Value) -> &str {
    case["case"].as_str().unwrap()
}

pub fn bytes(pieces: &Value) -> Vec<u8> {
    pieces.as_array().unwrap().iter().flat_map(piece).collect()
}

fn piece(piece: &Value) -> Vec<u8> {
    if let Some(text) = piece.as_str() {
        return text.as_bytes().to_vec();
    }
    if let Some(hex) = piece["hex"].as_str() {
        let pairs = hex.as_bytes().chunks(2);
        let pairs = pairs.map(|pair| std::str::from_utf8(pair).unwrap());
        return pairs.map(|p| u8::from_str_radix(p, 16).unwrap()).collect();
    }
    let times = piece["times"].as_u64().unwrap();
    let text = piece["repeat"].as_str().unwrap();
    text.repeat(times.try_into().unwrap()).into_bytes()
}

pub fn side(case: &Value) -> Side {
    match case["from"].as_str() {
        Some("go") => Side::Go,
        Some("rust") => Side::Rust,
        other => panic!("{other:?}"),
    }
}

pub fn result_fits(answer: &wire::Answer, to: &str) -> bool {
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

// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::unwrap_used, clippy::indexing_slicing)]

use serde_json::Value;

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

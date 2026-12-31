// SPDX-License-Identifier: GPL-2.0-or-later

use serde::{Deserialize, Serialize};

use crate::limits;

const LETTERS: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

#[derive(Clone, Debug, Default, Deserialize, Eq, PartialEq, Serialize)]
#[serde(try_from = "String", into = "String")]
pub struct Bytes(Vec<u8>);

impl Bytes {
    pub fn new(bytes: Vec<u8>) -> Option<Self> {
        (bytes.len() <= limits::PIECE).then_some(Self(bytes))
    }

    pub fn get(&self) -> &[u8] {
        &self.0
    }
}

impl TryFrom<String> for Bytes {
    type Error = String;

    fn try_from(text: String) -> Result<Self, String> {
        let bytes = decode(&text).ok_or("these bytes aren't in base64")?;
        Self::new(bytes).ok_or_else(|| format!("more than {} bytes", limits::PIECE))
    }
}

impl From<Bytes> for String {
    fn from(bytes: Bytes) -> Self {
        encode(&bytes.0)
    }
}

fn encode(bytes: &[u8]) -> String {
    let mut text = String::with_capacity(bytes.len().div_ceil(3) * 4);
    for group in bytes.chunks(3) {
        let mut three = group.iter().copied().chain([0, 0]);
        let mut next = || u32::from(three.next().unwrap_or(0));
        let bits = next() << 16 | next() << 8 | next();
        for place in 0..4 {
            let number = bits >> (18 - 6 * place) & 63;
            let letter = LETTERS.get(number as usize);
            let there = place <= group.len();
            text.push(letter.filter(|_| there).map_or('=', |b| char::from(*b)));
        }
    }
    text
}

fn decode(text: &str) -> Option<Vec<u8>> {
    let text = text.as_bytes();
    if !text.len().is_multiple_of(4) {
        return None;
    }
    let end = text.iter().rev().take_while(|b| **b == b'=').count();
    if end > 2 {
        return None;
    }
    let letters = text.len() - end;
    let mut bytes = Vec::with_capacity(letters * 3 / 4);
    let (mut bits, mut held) = (0_u32, 0);
    for letter in text.iter().take(letters) {
        bits = bits << 6 | value(*letter)?;
        held += 6;
        if held >= 8 {
            held -= 8;
            bytes.push((bits >> held) as u8);
            bits &= (1 << held) - 1;
        }
    }
    (bits == 0).then_some(bytes)
}

fn value(letter: u8) -> Option<u32> {
    let number = match letter {
        b'A'..=b'Z' => letter - b'A',
        b'a'..=b'z' => letter - b'a' + 26,
        b'0'..=b'9' => letter - b'0' + 52,
        b'+' => 62,
        b'/' => 63,
        _ => return None,
    };
    Some(number.into())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn known_texts_go_both_ways() {
        for (bytes, text) in [
            ("", ""),
            ("f", "Zg=="),
            ("fo", "Zm8="),
            ("foo", "Zm9v"),
            ("foob", "Zm9vYg=="),
            ("fooba", "Zm9vYmE="),
            ("foobar", "Zm9vYmFy"),
        ] {
            assert_eq!(encode(bytes.as_bytes()), text);
            assert_eq!(decode(text).as_deref(), Some(bytes.as_bytes()));
        }
    }

    #[test]
    fn every_byte_comes_back() {
        for length in [255, 256, 257] {
            let bytes: Vec<u8> = (0..length).map(|i: u16| i as u8).rev().collect();
            assert_eq!(decode(&encode(&bytes)), Some(bytes));
        }
    }

    #[test]
    fn a_text_with_a_mistake_is_refused() {
        for text in [
            "A", "AA", "AAA", "A===", "====", "AA=A", "Zh==", "Zm9=", "Zg==Zg==", "Z\n==", "Z-==",
        ] {
            assert_eq!(decode(text), None, "{text}");
        }
    }
}

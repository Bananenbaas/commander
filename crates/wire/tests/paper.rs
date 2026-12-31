// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use common::{cases, name};
use serde_json::Value;
use wire::{Bytes, Call, Count, Message, Order, Piece, Side, Unit, Use, Within, limits};

fn pieces(name: &str, bytes: usize, order: fn(Piece) -> Order) -> Vec<Message> {
    let all = vec![0xa5; bytes];
    let of = u8::try_from(all.chunks(limits::PIECE).count()).unwrap();
    let calls = all.chunks(limits::PIECE).enumerate().map(|(at, chunk)| {
        let piece = Piece {
            name: name.into(),
            piece: u8::try_from(at + 1).unwrap(),
            of,
            data: Bytes::new(chunk.to_vec()).unwrap(),
        };
        Message::Call(Call {
            id: Count::new(1).unwrap(),
            of: Some(Use {
                unit: Unit::new(1).unwrap(),
                r#gen: Count::new(1).unwrap(),
            }),
            within: Within::new(2000).unwrap(),
            order: order(piece),
        })
    });
    calls.collect()
}

fn check(step: &Value) -> usize {
    let bytes = || usize::try_from(step["bytes"].as_u64().unwrap()).unwrap();
    for (key, side) in [("go", Side::Go), ("rust", Side::Rust)] {
        if step[key].is_object() {
            wire::read(step[key].to_string().as_bytes(), side).unwrap();
            return 1;
        }
    }
    let (calls, side) = if let Some(blob) = step["blob"].as_str() {
        (pieces(blob, bytes(), Order::Blob), Side::Go)
    } else if let Some(keep) = step["keep"].as_str() {
        (pieces(keep, bytes(), Order::Keep), Side::Rust)
    } else {
        assert!(step["missing"].as_str().is_some_and(|why| !why.is_empty()));
        return 0;
    };
    for call in &calls {
        let line = call.write().unwrap();
        let back = wire::read(&line[..line.len() - 1], side).unwrap();
        assert_eq!(&back, call);
    }
    calls.len()
}

#[test]
fn what_fits_is_a_real_message_and_what_does_not_is_said() {
    let cases = cases(include_str!("../cases/paper.jsonl"));
    assert_eq!(cases.len(), 3);
    for case in cases {
        let steps = case["steps"].as_array().unwrap();
        let messages: usize = steps.iter().map(check).sum();
        assert!(messages > 0, "{}", name(&case));
        let missing = steps.iter().any(|step| step["missing"].is_string());
        assert_eq!(case["fits"], !missing, "{}", name(&case));
    }
}

#[test]
fn the_pictures_and_the_background_of_the_kb7_take_the_pieces_that_were_counted() {
    assert_eq!(pieces("picture", 63_048, Order::Blob).len() * 15, 30);
    assert_eq!(pieces("background", 768_000, Order::Blob).len(), 24);
}

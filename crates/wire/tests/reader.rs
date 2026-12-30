// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::io::{self, Read};

use common::{bytes, cases, name};
use serde_json::Value;
use wire::{End, Line, Lines, limits};

struct Slowly<'a>(&'a [u8], usize);

impl Read for Slowly<'_> {
    fn read(&mut self, into: &mut [u8]) -> io::Result<usize> {
        let most = into.len().min(self.1);
        self.0.read(&mut into[..most])
    }
}

fn all(from: impl Read) -> (Vec<Option<Vec<u8>>>, &'static str) {
    let mut lines = Lines::new(from);
    let mut out = Vec::new();
    loop {
        match lines.next() {
            Ok(Line::Whole(line)) => out.push(Some(line.to_vec())),
            Ok(Line::TooLong) => out.push(None),
            Err(End::Closed) => return (out, "closed"),
            Err(End::Cut) => return (out, "cut"),
            Err(End::TooLong) => return (out, "too_long"),
            Err(End::Failed(why)) => panic!("{why}"),
        }
    }
}

fn wanted(case: &Value) -> Vec<Option<Vec<u8>>> {
    let out = case["out"].as_array().unwrap().iter();
    let line = |line: &Value| (line != "too_long").then(|| bytes(line));
    out.map(line).collect()
}

#[test]
fn the_cases_hold_however_the_bytes_arrive() {
    for case in cases(include_str!("../cases/reader.jsonl")) {
        let input = bytes(&case["input"]);
        for step in [1, 7, 4096, usize::MAX] {
            let (out, end) = all(Slowly(&input, step));
            assert_eq!(end, case["end"], "{} by {step}", name(&case));
            assert!(out == wanted(&case), "{} by {step}", name(&case));
        }
    }
}

#[test]
fn a_flood_without_a_line_end_stops_soon_after_the_limit() {
    struct Flood(usize);
    impl Read for Flood {
        fn read(&mut self, into: &mut [u8]) -> io::Result<usize> {
            into.fill(b'[');
            self.0 += into.len();
            Ok(into.len())
        }
    }
    let mut flood = Flood(0);
    assert_eq!(all(&mut flood).1, "too_long");
    assert!(flood.0 <= limits::END + limits::LINE, "{}", flood.0);
}

#[test]
fn an_interrupted_read_is_tried_again_and_another_error_ends_it() {
    struct Bad(Vec<io::ErrorKind>);
    impl Read for Bad {
        fn read(&mut self, _: &mut [u8]) -> io::Result<usize> {
            Err(self.0.remove(0).into())
        }
    }
    let kinds = vec![io::ErrorKind::Interrupted, io::ErrorKind::BrokenPipe];
    let mut lines = Lines::new(Bad(kinds));
    let Err(End::Failed(why)) = lines.next() else {
        panic!("no error");
    };
    assert_eq!(why.kind(), io::ErrorKind::BrokenPipe);
}

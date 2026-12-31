// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::unwrap_used, clippy::indexing_slicing)]

pub mod bench;
pub mod toy;

use std::io::{PipeReader, PipeWriter, Write, pipe};
use std::sync::mpsc::{Receiver, channel};
use std::thread;
use std::time::{Duration, Instant};

use devices::{Ended, FamilyMaker, Program, run};
use family_razer::{Models, Razer};
use serde_json::Value;
use sim::Computer;
use sim::razer::TOYS;
use wire::{Line, Lines};

pub const LONG: Duration = Duration::from_secs(10);
pub const TICK: Duration = Duration::from_millis(2);

pub const HELLO: &str = r#"{"id":1,"call":"hello","within":15000,"args":{"protocol":1,"log":"info","families":["razer"]}}"#;
pub const STOP: &str = r#"{"id":3,"call":"stop","within":1000,"args":{"why":"quit"}}"#;

pub fn ping(id: usize) -> String {
    format!(r#"{{"id":{id},"call":"ping","within":1000,"args":{{}}}}"#)
}

pub struct Go {
    to: Option<PipeWriter>,
    from: Receiver<Value>,
    ended: Receiver<Ended>,
}

impl Go {
    pub fn with(program: Program) -> Self {
        let (input, to) = pipe().unwrap();
        let (from, output) = pipe().unwrap();
        Self {
            to: Some(to),
            from: values(from),
            ended: ended(move || run(program, input, output)),
        }
    }

    pub fn say(&mut self, line: &[u8]) {
        let to = self.to.as_mut().unwrap();
        let _ = to.write_all(line).and_then(|()| to.write_all(b"\n"));
    }

    pub fn hears(&self) -> Value {
        self.from.recv_timeout(LONG).unwrap()
    }

    pub fn hears_within(&self, wait: Duration) -> Option<Value> {
        self.from.recv_timeout(wait).ok()
    }

    pub fn hears_nothing_more(&self) {
        let more = self.from.recv_timeout(LONG);
        assert!(more.is_err(), "{more:?}");
    }

    pub fn only_lets_go(&self) {
        while let Ok(line) = self.from.recv_timeout(LONG) {
            let state = &line["data"]["state"];
            assert!(state == "stopping" || state == "closed", "{line}");
        }
    }

    pub fn close(&mut self) {
        self.to = None;
    }

    pub fn ended_within(&self, wait: Duration) -> Option<Ended> {
        self.ended.recv_timeout(wait).ok()
    }

    pub fn ended(&self) -> Ended {
        self.ended.recv_timeout(LONG).unwrap()
    }
}

pub fn ended(work: impl FnOnce() -> Ended + Send + 'static) -> Receiver<Ended> {
    let (to, from) = channel();
    thread::spawn(move || to.send(work()));
    from
}

pub fn values(from: PipeReader) -> Receiver<Value> {
    let (to, values) = channel();
    thread::spawn(move || {
        let mut lines = Lines::new(from);
        while let Ok(Line::Whole(line)) = lines.next() {
            wire::read(line, wire::Side::Rust).unwrap();
            to.send(serde_json::from_slice(line).unwrap()).unwrap();
        }
    });
    values
}

pub fn razer_toys() -> FamilyMaker<Razer> {
    FamilyMaker::with(Models::made_up(TOYS))
}

pub fn without_devices() -> Program {
    Program::new(|| Ok(Computer::with(&[]))).with_tick(TICK)
}

pub fn until(what: &str, is_so: impl Fn() -> bool) {
    let start = Instant::now();
    while !is_so() {
        assert!(start.elapsed() < LONG, "not yet: {what}");
        thread::yield_now();
    }
}

pub fn code(answer: &Value) -> &str {
    answer["error"]["code"].as_str().unwrap_or("")
}

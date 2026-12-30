// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::collections::BTreeMap;

use common::{cases, name};
use serde_json::Value;
use wire::{Event, Message, Order, Report, Side, State, Subject, Unit};

#[derive(Default)]
struct Known {
    newest: u64,
    n: u64,
    down: Vec<u16>,
}

#[derive(Default)]
struct Rules(BTreeMap<Unit, Known>);

impl Rules {
    fn all(&self) -> Vec<Unit> {
        self.0.keys().copied().collect()
    }

    fn holding(&self) -> Vec<Unit> {
        let holding = self.0.iter().filter(|(_, known)| !known.down.is_empty());
        holding.map(|(unit, _)| *unit).collect()
    }

    fn event(&mut self, event: &Event) -> (Vec<Unit>, bool) {
        let (unit, n, r#gen) = match event.subject {
            Subject::Use(of, n) => (of.unit, n.get(), Some(of.r#gen.get())),
            Subject::Unit(unit, n) => (unit, n.get(), None),
            Subject::Program => return (Vec::new(), false),
        };
        let known = self.0.get_mut(&unit).unwrap();
        let gap = n != known.n + 1;
        known.n = n;
        let old = r#gen.is_some_and(|r#gen| r#gen < known.newest);
        let mut lost = gap;
        if !old {
            match &event.report {
                Report::Status(status) => lost |= status.state != State::Ready,
                Report::Gone(_) => lost = true,
                Report::Press(press) if press.down => known.down.push(press.index),
                Report::Press(press) => known.down.retain(|index| *index != press.index),
                Report::Log(_)
                | Report::Health(_)
                | Report::Fault(_)
                | Report::Found(_)
                | Report::Progress(_) => {}
            }
        }
        if lost {
            known.down.clear();
        }
        (if lost { vec![unit] } else { Vec::new() }, old)
    }

    fn step(&mut self, step: &Value) -> (Vec<Unit>, bool) {
        match step["happens"].as_str() {
            Some("sleep_next" | "process_ended") => return (self.all(), false),
            Some("ping_late") => return (self.holding(), false),
            Some("thread_quiet") => return (Vec::new(), false),
            Some(other) => panic!("{other}"),
            None => {}
        }
        let (side, line) = if step["go"].is_null() {
            (Side::Rust, &step["rust"])
        } else {
            (Side::Go, &step["go"])
        };
        match wire::read(line.to_string().as_bytes(), side).unwrap() {
            Message::Event(event) => self.event(&event),
            Message::Call(call) => {
                if let (Order::Use(_), Some(of)) = (&call.order, call.of) {
                    let known = self.0.entry(of.unit).or_default();
                    known.newest = of.r#gen.get();
                    known.n = known.n.max(1);
                }
                (Vec::new(), false)
            }
            Message::Answer(_) => (Vec::new(), false),
        }
    }
}

#[test]
fn the_cases_follow_from_the_rules() {
    for case in cases(include_str!("../cases/keys.jsonl")) {
        let mut rules = Rules::default();
        for (at, step) in case["steps"].as_array().unwrap().iter().enumerate() {
            let (released, ignored) = rules.step(step);
            let released: Vec<String> = released.iter().map(Unit::to_string).collect();
            let wanted: Vec<&str> = step["release"].as_array().map_or(Vec::new(), |units| {
                units.iter().map(|unit| unit.as_str().unwrap()).collect()
            });
            assert_eq!(released, wanted, "{} step {at}", name(&case));
            assert_eq!(ignored, step["ignore"] == true, "{} step {at}", name(&case));
        }
    }
}

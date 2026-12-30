// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::collections::BTreeMap;

use common::{cases, name};
use serde_json::Value;
use wire::{Answer, Call, CallName, Event, Message, Order, Report, Side, State, Subject, Unit};

#[derive(Default)]
struct Known {
    newest: u64,
    n: u64,
    ready: bool,
    left: bool,
    down: Vec<u16>,
}

#[derive(Default)]
struct Rules {
    units: BTreeMap<Unit, Known>,
    stopped: bool,
    resting: Option<u64>,
    calls: BTreeMap<u64, CallName>,
}

#[derive(Debug, Default, PartialEq)]
struct Did {
    released: Vec<Unit>,
    ignored: bool,
    passed: bool,
}

impl Rules {
    fn shut(&mut self) -> Did {
        for known in self.units.values_mut() {
            known.ready = false;
            known.down.clear();
        }
        released(self.units.keys().copied().collect())
    }

    fn holding(&self) -> Vec<Unit> {
        let holding = self
            .units
            .iter()
            .filter(|(_, known)| !known.down.is_empty());
        holding.map(|(unit, _)| *unit).collect()
    }

    fn event(&mut self, event: &Event) -> Did {
        let (unit, n, r#gen) = match event.subject {
            Subject::Use(of, n) => (of.unit, n.get(), Some(of.r#gen.get())),
            Subject::Unit(unit, n) => (unit, n.get(), None),
            Subject::Program if matches!(event.report, Report::Fault(_)) => return self.shut(),
            Subject::Program => return Did::default(),
        };
        let may_open = !self.stopped && self.resting.is_none();
        let known = self.units.get_mut(&unit).unwrap();
        let mut lost = n != known.n + 1;
        let ignored = n <= known.n || r#gen.is_some_and(|r#gen| r#gen != known.newest);
        known.n = known.n.max(n);
        let mut press = None;
        if !ignored {
            match &event.report {
                Report::Status(status) if status.state == State::Ready => {
                    known.ready = may_open && !known.left;
                }
                Report::Status(_) | Report::Fault(_) | Report::Gone(_) => {
                    known.ready = false;
                    lost = true;
                }
                Report::Press(one) => press = known.ready.then_some(one),
                Report::Log(_) | Report::Health(_) | Report::Found(_) | Report::Progress(_) => {}
            }
        }
        if lost {
            known.down.clear();
        }
        match press {
            Some(press) if press.down => known.down.push(press.index),
            Some(press) => known.down.retain(|index| *index != press.index),
            None => {}
        }
        Did {
            released: if lost { vec![unit] } else { Vec::new() },
            ignored,
            passed: press.is_some(),
        }
    }

    fn call(&mut self, call: &Call) -> Did {
        self.calls.insert(call.id.get(), call.order.name());
        match (&call.order, call.of) {
            (Order::Use(_), Some(of)) => {
                let known = self.units.entry(of.unit).or_default();
                known.newest = of.r#gen.get();
                known.n = known.n.max(1);
                (known.ready, known.left) = (false, false);
            }
            (Order::Release(_), Some(of)) => {
                let known = self.units.get_mut(&of.unit).unwrap();
                (known.ready, known.left) = (false, true);
                known.down.clear();
                return released(vec![of.unit]);
            }
            (Order::Sleep(_), _) => self.resting = Some(call.id.get()),
            _ => {}
        }
        Did::default()
    }

    fn answer(&mut self, answer: &Answer) -> Did {
        let id = answer.id.unwrap().get();
        let wakes = matches!(self.calls[&id], CallName::Sleep | CallName::Wake);
        if wakes && self.resting.is_some_and(|sleep| id >= sleep) {
            self.resting = None;
        }
        Did::default()
    }

    fn step(&mut self, step: &Value) -> Did {
        match step["happens"].as_str() {
            Some("process_ended") => return self.shut(),
            Some("sleep_next") => {
                self.resting = Some(u64::MAX);
                return self.shut();
            }
            Some("stop_next") => {
                self.stopped = true;
                return self.shut();
            }
            Some("ping_late") => return released(self.holding()),
            Some("thread_quiet") => return Did::default(),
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
            Message::Call(call) => self.call(&call),
            Message::Answer(answer) => self.answer(&answer),
        }
    }
}

fn released(units: Vec<Unit>) -> Did {
    Did {
        released: units,
        ..Did::default()
    }
}

fn wanted(step: &Value) -> Did {
    let unit = |name: &Value| {
        let number = name.as_str().unwrap().trim_start_matches('u');
        Unit::new(number.parse().unwrap()).unwrap()
    };
    let units = step["release"].as_array();
    let ignored = step["ignore"] == true;
    Did {
        released: units.map_or(Vec::new(), |units| units.iter().map(unit).collect()),
        ignored,
        passed: step["rust"]["event"] == "press" && !ignored && step["blocked"] != true,
    }
}

#[test]
fn the_cases_follow_from_the_rules() {
    for case in cases(include_str!("../cases/keys.jsonl")) {
        let mut rules = Rules::default();
        for (at, step) in case["steps"].as_array().unwrap().iter().enumerate() {
            assert_eq!(rules.step(step), wanted(step), "{} step {at}", name(&case));
        }
    }
}

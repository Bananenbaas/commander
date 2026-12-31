// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::collections::{BTreeMap, BTreeSet};
use std::thread;
use std::time::Duration;

use common::bench::{Bench, colors};
use common::toy::{TOY, Toy};
use common::{LONG, until};
use serde_json::{Value, json};
use sim::razer::{KEYBOARD, keyboard};
use sim::{Fault, Pretend};

const SEEDS: u64 = 8;
const EVENTS: usize = 70;
const SYNAPSE: &str = "RazerAppEngine.exe";
const AFTER_THE_LOOK: usize = 1;

struct Chance(u64);

impl Chance {
    fn below(&mut self, most: u64) -> u64 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        self.0 % most
    }
}

#[derive(Default)]
struct Unit {
    key: String,
    n: u64,
    r#gen: u64,
    revs: BTreeMap<u64, u64>,
    used: bool,
    paused: bool,
    pausing: Option<u64>,
}

struct Run {
    bench: Bench,
    keyboard: Pretend,
    units: BTreeMap<String, Unit>,
    calls: BTreeMap<u64, (&'static str, String)>,
    answered: BTreeSet<u64>,
    said: Vec<String>,
    last_gen: u64,
    last_rev: u64,
    sleeping: Option<u64>,
    asleep: bool,
    quiet: Option<usize>,
    synapse: Option<usize>,
    unplugged: bool,
}

impl Run {
    fn new() -> Self {
        let keyboard = keyboard([1, 3]);
        Self {
            bench: Bench::new(&[keyboard.clone(), Toy::plug()]),
            keyboard,
            units: BTreeMap::new(),
            calls: BTreeMap::new(),
            answered: BTreeSet::new(),
            said: Vec::new(),
            last_gen: 0,
            last_rev: 0,
            sleeping: None,
            asleep: false,
            quiet: None,
            synapse: None,
            unplugged: false,
        }
    }

    fn hears(&mut self, line: &Value) {
        self.said.push(format!("<- {line}"));
        if let Some(id) = line["id"].as_u64() {
            assert!(self.answered.insert(id), "a second answer: {line}");
            let (name, unit) = self.calls[&id].clone();
            if line["result"].is_object() {
                self.worked(id, name, &unit);
            }
            return;
        }
        let Some(name) = line["unit"].as_str() else {
            return;
        };
        if line["event"] == "found" {
            let key = line["data"]["key"].as_str().unwrap().to_string();
            let new = Unit {
                key,
                ..Unit::default()
            };
            assert!(self.units.insert(name.into(), new).is_none());
        }
        let asleep = self.asleep;
        let unit = self.units.get_mut(name).unwrap();
        unit.n += 1;
        assert_eq!(line["n"], unit.n, "{line}");
        if line["event"] == "gone" {
            self.units.remove(name);
            return;
        }
        let data = &line["data"];
        if data["state"] == "ready" {
            assert!(!asleep, "ready during a sleep");
            assert_eq!(line["gen"], unit.r#gen);
            assert!(unit.used && !unit.paused, "{line}");
        }
        if let (Some(r#gen), Some(rev)) = (line["gen"].as_u64(), data["rev"].as_u64()) {
            let last = unit.revs.entry(r#gen).or_default();
            assert!(rev >= *last, "rev {rev} after {last}");
            *last = rev;
        }
    }

    fn worked(&mut self, id: u64, name: &str, unit: &str) {
        let mut quiet = false;
        if name == "sleep" && self.sleeping == Some(id) {
            (self.asleep, quiet) = (true, true);
        }
        if let Some(unit) = self.units.get_mut(unit) {
            let paused = name == "pause" && unit.pausing == Some(id);
            let released = name == "release";
            unit.paused |= paused;
            unit.used &= !released;
            quiet = (paused || released) && unit.key != "toy";
        }
        if quiet {
            self.quiet.get_or_insert(self.keyboard.steps());
        }
    }
    fn drains(&mut self) {
        while let Some(line) = self.bench.go.hears_within(Duration::from_millis(1)) {
            self.hears(&line);
        }
    }

    fn catches_up(&mut self) {
        let id = self.bench.tells_all("ping");
        self.calls.insert(id, ("ping", String::new()));
        while !self.answered.contains(&id) {
            let line = self.bench.go.hears_within(LONG).unwrap();
            self.hears(&line);
        }
        if let Some(steps) = self.quiet {
            assert_eq!(self.keyboard.steps(), steps, "a packet where none may be");
        }
        if let Some(sent) = self.synapse {
            let more = self.keyboard.sent().len() - sent;
            assert!(more <= AFTER_THE_LOOK, "{more} packets beside Synapse");
        }
    }

    fn calls(&mut self, name: &'static str, unit: Option<&str>, args: Value) -> u64 {
        let of = unit.map(|unit| (unit, self.units[unit].r#gen.max(1)));
        let id = self.bench.call(name, of, args);
        self.said.push(format!("-> {name} {of:?} is {id}"));
        self.calls.insert(id, (name, unit.unwrap_or("").into()));
        id
    }

    fn may_send(&mut self, unit: Option<&str>) {
        let ours = unit.is_none_or(|unit| self.units[unit].key != "toy");
        if ours {
            self.quiet = None;
        }
    }

    fn step(&mut self, chance: &mut Chance) {
        self.catches_up();
        let names: Vec<String> = self.units.keys().cloned().collect();
        let which = usize::try_from(chance.below(2)).unwrap();
        let unit = names.get(which).cloned();
        match (chance.below(20), unit.as_deref()) {
            (0..=2, Some(unit)) if !self.units[unit].used => {
                self.last_gen += 1;
                let last = self.last_gen;
                self.may_send(Some(unit));
                let known = self.units.get_mut(unit).unwrap();
                (known.r#gen, known.used, known.paused) = (last, true, false);
                known.pausing = None;
                self.calls("use", Some(unit), json!({}));
            }
            (0..=6, Some(unit)) => {
                self.last_rev += 1;
                self.calls("apply", Some(unit), colors(self.last_rev));
            }
            (7, Some(unit)) if self.units[unit].used => {
                self.calls("release", Some(unit), json!({}));
            }
            (8, Some(unit)) if self.units[unit].used => {
                let id = self.calls("pause", Some(unit), json!({}));
                self.units.get_mut(unit).unwrap().pausing = Some(id);
            }
            (9, Some(unit)) => {
                self.may_send(Some(unit));
                let known = self.units.get_mut(unit).unwrap();
                (known.paused, known.pausing) = (false, None);
                self.calls("resume", Some(unit), json!({}));
            }
            (10, _) => {
                self.sleeping = Some(self.calls("sleep", None, json!({})));
            }
            (11, _) => {
                self.may_send(None);
                (self.asleep, self.sleeping) = (false, None);
                self.calls("wake", None, json!({}));
            }
            (12, _) => {
                self.unplugged = !self.unplugged;
                if self.unplugged {
                    self.keyboard.unplug();
                } else {
                    self.keyboard.plug_in();
                }
                self.said.push(format!("-- unplugged {}", self.unplugged));
                self.calls("devices_changed", None, json!({}));
            }
            (13, _) if self.synapse.is_none() => {
                self.said.push("-- synapse starts".into());
                self.bench.computer.starts(SYNAPSE);
                self.synapse = Some(self.keyboard.sent().len());
            }
            (13 | 14, _) => {
                self.said.push("-- synapse ends".into());
                self.synapse = None;
                self.bench.computer.ends(SYNAPSE);
            }
            (15, _) => {
                let faults = [Fault::NoAnswer, Fault::Busy, Fault::ShortAnswer];
                let fault = faults[usize::try_from(chance.below(3)).unwrap()];
                let at = self.keyboard.steps() + usize::try_from(chance.below(8)).unwrap();
                self.said.push(format!("-- {fault:?} at {at}"));
                self.keyboard.fault_at(at, fault);
            }
            (16, Some(unit)) if self.units[unit].key == "toy" => {
                self.said.push("-- the toy breaks".into());
                self.bench.toy.panics_in("show");
            }
            (17, Some(unit)) if self.units[unit].key == "toy" => {
                self.last_rev += 1;
                self.calls("save", Some(unit), colors(self.last_rev));
            }
            (17, _) => {
                let at = self.keyboard.steps() + 1;
                self.said.push(format!("-- it hangs at {at}"));
                self.keyboard.fault_at(at, Fault::CancelNeverEnds);
            }
            (18, _) => {
                self.said.push("-- it goes on".into());
                self.keyboard.let_go();
            }
            _ => {
                let time = Duration::from_millis(500 * chance.below(8));
                self.said.push(format!("-- {time:?} later"));
                self.bench.later(time);
            }
        }
        self.drains();
    }

    fn ends(mut self) {
        self.catches_up();
        self.keyboard.let_go();
        self.calls("stop", None, json!({"why": "quit"}));
        while self.answered.len() < self.calls.len() {
            let line = self.bench.go.hears_within(LONG).unwrap();
            self.hears(&line);
        }
        self.bench.go.ended();
        assert_eq!(self.keyboard.open_handles(), 0);
        assert!(self.bench.is_free(KEYBOARD) && self.bench.is_free(TOY));
        until("no thread is left", || self.bench.toy.is_let_go());
    }
}

fn goes(seed: u64) {
    let mut run = Some(Run::new());
    let told = TellsWhat(seed, &mut run);
    let mut chance = Chance(seed.wrapping_mul(0x9e37_79b9_7f4a_7c15));
    for _ in 0..EVENTS {
        if let Some(run) = told.1.as_mut() {
            run.step(&mut chance);
        }
    }
    let done = told.1.take();
    drop(told);
    done.unwrap().ends();
}

struct TellsWhat<'a>(u64, &'a mut Option<Run>);

impl Drop for TellsWhat<'_> {
    fn drop(&mut self) {
        if let Some(run) = self.1 {
            eprintln!("seed {}:\n{}", self.0, run.said.join("\n"));
        }
    }
}

#[test]
fn whatever_happens_in_whatever_order_the_rules_are_kept() {
    let seeds = option_env!("COMMANDER_SEEDS").and_then(|seeds| seeds.parse().ok());
    let seeds: Vec<u64> = (1..=seeds.unwrap_or(SEEDS)).collect();
    for some in seeds.chunks(8) {
        thread::scope(|scope| {
            for &seed in some {
                scope.spawn(move || goes(seed));
            }
        });
    }
}

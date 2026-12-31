// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering::SeqCst};
use std::sync::{Arc, Mutex, PoisonError};
use std::thread::{current, yield_now};
use std::time::{Duration, Instant};

use devices::{NotAlone, Program};
use hid::Devices;
use model::UsbId;
use serde_json::{Value, json};
use sim::{Computer, Pretend};

use super::toy::Toy;
use super::{Go, LONG, TICK, razer_toys};

const STEP: Duration = Duration::from_millis(500);
const NEVER: Duration = Duration::from_secs(3600);
pub const LISTS_APART: Duration = Duration::from_millis(250);

pub type Take = Box<dyn Fn() -> Result<Devices, NotAlone> + Send + Sync>;

pub struct Bench {
    pub go: Go,
    pub computer: Computer,
    pub devices: Devices,
    pub toy: Toy,
    clock: Clock,
    last: u64,
}

#[derive(Clone)]
struct Clock {
    now: Arc<Mutex<Instant>>,
    looks: Arc<AtomicUsize>,
    broken: Arc<AtomicBool>,
}

impl Clock {
    fn look(&self) -> Instant {
        if current().name() != Some("reader") && current().name() != Some("device") {
            assert!(!self.broken.load(SeqCst), "the clock went wrong");
            self.looks.fetch_add(1, SeqCst);
        }
        *self.now.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

pub fn color(rev: u64, color: &str) -> Value {
    let zone = json!({"id": "keys", "effect": "color", "colors": [color], "brightness": 100});
    json!({"rev": rev, "parts": [{"part": "lighting", "zones": [zone]}]})
}

pub fn colors(rev: u64) -> Value {
    color(rev, &format!("#{rev:06x}"))
}

fn toys(take: Take) -> Program {
    Program::without_makers(take).with_maker(razer_toys())
}

impl Bench {
    pub fn new(connected: &[Pretend]) -> Self {
        Self::with(connected, |take| toys(take).with_list_within(NEVER))
    }

    pub fn that_gives_up_a_list(connected: &[Pretend]) -> Self {
        Self::with(connected, toys)
    }

    pub fn with_real_models(connected: &[Pretend]) -> Self {
        Self::with(connected, |take| Program::new(take).with_list_within(NEVER))
    }

    pub fn with(connected: &[Pretend], program: impl FnOnce(Take) -> Program) -> Self {
        let computer = Computer::new(connected);
        let devices = computer.devices();
        let clock = Clock {
            now: Arc::new(Mutex::new(Instant::now())),
            looks: Arc::default(),
            broken: Arc::default(),
        };
        let toy = Toy::default();
        let (taken, look) = (devices.clone(), clock.clone());
        let program = program(Box::new(move || Ok(taken.clone())))
            .with_maker(toy.clone())
            .with_clock(move || look.look())
            .with_tick(TICK);
        let families = program.families();
        let mut bench = Self {
            go: Go::with(program),
            computer,
            devices,
            toy,
            clock,
            last: 0,
        };
        let hello = json!({"protocol": 1, "log": "debug", "families": families});
        bench.call("hello", None, hello);
        let hello = bench.answer(1);
        assert_eq!(hello["result"]["families"], json!(families));
        bench
    }

    pub fn call(&mut self, name: &str, of: Option<(&str, u64)>, args: Value) -> u64 {
        let within = match name {
            "hello" => 15_000,
            "apply" => 10_000,
            "save" => 180_000,
            "sleep" => 1500,
            "ping" | "stop" => 1000,
            _ => 5000,
        };
        self.last += 1;
        let mut line = json!({"id": self.last, "call": name, "within": within, "args": args});
        if let Some((unit, r#gen)) = of {
            line["unit"] = json!(unit);
            line["gen"] = json!(r#gen);
        }
        self.go.say(line.to_string().as_bytes());
        if name == "devices_changed" {
            self.go.waits_until_all_is_read();
            self.passes(LISTS_APART);
        }
        self.last
    }

    pub fn tells(&mut self, name: &str, of: (&str, u64)) -> u64 {
        self.call(name, Some(of), json!({}))
    }

    pub fn tells_all(&mut self, name: &str) -> u64 {
        self.call(name, None, json!({}))
    }

    pub fn apply(&mut self, of: (&str, u64), wanted: Value) -> u64 {
        self.call("apply", Some(of), wanted)
    }

    pub fn save(&mut self, of: (&str, u64), rev: u64) -> u64 {
        self.call("save", Some(of), colors(rev))
    }

    pub fn hears(&mut self) -> Value {
        loop {
            let line = self.go.hears();
            if line["event"] != "log" {
                return line;
            }
        }
    }

    pub fn wait_for(&mut self, what: &str, is_it: impl Fn(&Value) -> bool) -> Value {
        let start = Instant::now();
        let mut others = Vec::new();
        while start.elapsed() < LONG {
            if let Some(line) = self.go.hears_within(LONG) {
                if is_it(&line) {
                    return line;
                }
                others.push(line);
            }
        }
        panic!("no {what} in {others:#?}");
    }

    pub fn answer(&mut self, id: u64) -> Value {
        self.wait_for(&format!("answer to {id}"), |line| line["id"] == id)
    }

    pub fn found(&mut self) -> Value {
        self.wait_for("found", |line| line["event"] == "found")
    }

    pub fn gone(&mut self, unit: &str) -> Value {
        self.wait_for("gone", |line| {
            line["event"] == "gone" && line["unit"] == unit
        })
    }

    pub fn state(&mut self, unit: &str, state: &str) -> Value {
        self.wait_for(&format!("{state} of {unit}"), |line| {
            line["event"] == "status" && line["unit"] == unit && line["data"]["state"] == state
        })
    }

    pub fn ready(&mut self, unit: &str, rev: Option<u64>) -> Value {
        self.wait_for(&format!("ready {rev:?} of {unit}"), |line| {
            let data = &line["data"];
            line["event"] == "status"
                && line["unit"] == unit
                && data["state"] == "ready"
                && data["rev"].as_u64() == rev
        })
    }

    pub fn uses(&mut self, of: (&str, u64)) {
        let id = self.tells("use", of);
        assert!(self.answer(id)["result"].is_object());
    }

    pub fn lit(connected: &[Pretend]) -> Self {
        Self::new(connected).with_a_color()
    }

    pub fn with_a_color(mut self) -> Self {
        self.found();
        self.uses(("u1", 1));
        let id = self.apply(("u1", 1), colors(1));
        self.ready("u1", Some(1));
        assert!(self.answer(id)["result"].is_object());
        self
    }

    pub fn alive(&mut self) -> Value {
        let id = self.tells_all("ping");
        self.answer(id)["result"].clone()
    }

    pub fn settled(&mut self) {
        let start = Instant::now();
        let seen = self.clock.looks.load(SeqCst);
        while self.clock.looks.load(SeqCst) < seen + 3 {
            assert!(start.elapsed() < LONG, "the router stands still");
            yield_now();
        }
    }

    pub fn later(&mut self, passes: Duration) {
        let most = if passes > LONG { LONG / 2 } else { STEP };
        let mut left = passes;
        while !left.is_zero() {
            let step = left.min(most);
            self.jumps(step);
            left -= step;
        }
    }

    pub fn jumps(&mut self, passes: Duration) {
        self.passes(passes);
        self.settled();
    }

    pub fn breaks(&self) {
        self.clock.broken.store(true, SeqCst);
    }

    pub fn passes(&self, time: Duration) {
        let now = self.clock.now.lock();
        *now.unwrap_or_else(PoisonError::into_inner) += time;
    }

    pub fn is_free(&self, usb: UsbId) -> bool {
        !self.devices.is_taken(usb)
    }

    pub fn stops(mut self) -> Vec<Value> {
        let id = self.call("stop", None, json!({"why": "quit"}));
        let mut heard = Vec::new();
        loop {
            let line = self.go.hears();
            let last = line["id"] == id;
            heard.push(line);
            if last {
                break;
            }
        }
        assert_eq!(self.go.ended(), devices::Ended::Stopped);
        self.go.hears_nothing_more();
        heard
    }
}

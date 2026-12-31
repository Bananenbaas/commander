// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;
#[path = "../../wire/tests/common/mod.rs"]
mod file;

use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use common::bench::LISTS_APART;
use common::{Go, TICK, razer_toys};
use devices::{Ended, Program};
use serde_json::{Value, json};
use sim::razer::keyboard;
use sim::{Computer, Pretend};

const SYNAPSE: &str = "RazerAppEngine.exe";

fn without_detail(mut line: Value) -> Value {
    if line["error"].is_object() {
        assert_ne!(line["error"]["detail"], "");
        line["error"]["detail"] = json!("");
    }
    line
}

fn word(ended: &Ended) -> &'static str {
    match ended {
        Ended::Stopped => "stopped",
        Ended::Closed => "closed",
        Ended::TooLong => "too_long",
        Ended::Failed(_) => "failed",
    }
}

struct Pc {
    computer: Computer,
    keyboard: Pretend,
    now: Arc<Mutex<Instant>>,
}

impl Pc {
    fn new() -> Self {
        let keyboard = keyboard([1, 3]);
        keyboard.unplug();
        Self {
            computer: Computer::new(std::slice::from_ref(&keyboard)),
            keyboard,
            now: Arc::new(Mutex::new(Instant::now())),
        }
    }

    fn program(&self) -> Program {
        let (devices, now) = (self.computer.devices(), self.now.clone());
        Program::without_makers(move || Ok(devices.clone()))
            .with_maker(razer_toys())
            .with_clock(move || *now.lock().unwrap())
            .with_tick(TICK)
    }

    fn happens(&self, what: &str) {
        match what {
            "plugged_in" => self.keyboard.plug_in(),
            "unplugged" => self.keyboard.unplug(),
            "maker_software_starts" => self.computer.starts(SYNAPSE),
            "maker_software_ends" => {
                self.computer.ends(SYNAPSE);
                *self.now.lock().unwrap() += Duration::from_secs(2);
            }
            other => panic!("nothing is called {other}"),
        }
    }
}

#[test]
fn the_program_keeps_to_the_cases() {
    for case in file::cases(include_str!("../../wire/cases/talk.jsonl")) {
        let name = file::name(&case);
        let pc = Pc::new();
        let mut go = Go::with(pc.program());
        for step in case["steps"].as_array().unwrap() {
            if let Some(what) = step["happens"].as_str() {
                pc.happens(what);
            } else if step["go"].is_object() {
                go.say(step["go"].to_string().as_bytes());
                if step["go"]["call"] == "devices_changed" {
                    go.waits_until_all_is_read();
                    *pc.now.lock().unwrap() += LISTS_APART;
                }
            } else if step["go_text"].is_array() {
                go.say(&file::bytes(&step["go_text"]));
            } else {
                assert_eq!(without_detail(go.hears()), step["rust"], "{name}");
            }
        }
        if case["ends"] == "closed" {
            go.close();
        }
        assert_eq!(word(&go.ended()), case["ends"], "{name}");
        go.only_lets_go();
        assert_eq!(pc.keyboard.open_handles(), 0, "{name}");
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::sync::Arc;
use std::sync::atomic::{AtomicU32, Ordering::SeqCst};
use std::time::{Duration, Instant};

use common::{Go, HELLO, STOP, TICK, code, ping, until};
use devices::{NotAlone, Program};
use sim::Computer;

const NAME: &str = "a name of a test";

fn beside(computer: &Computer) -> Program {
    let computer = computer.clone();
    Program::new(move || computer.start_a_program(NAME).map_err(NotAlone::from)).with_tick(TICK)
}

#[test]
fn nothing_is_listed_before_the_other_copy_has_ended() {
    let computer = Computer::new(&[]);
    let other = computer.start_a_program(NAME).unwrap();
    let mut go = Go::with(beside(&computer));
    go.say(HELLO.as_bytes());
    go.say(ping(2).as_bytes());
    assert_eq!(code(&go.hears()), "not_allowed");
    assert_eq!(computer.lists(), 0);
    drop(other);
    assert!(go.hears()["result"].is_object());
}

#[test]
fn after_ten_seconds_the_answer_is_that_another_copy_runs() {
    let computer = Computer::new(&[]);
    let other = computer.start_a_program(NAME).unwrap();
    let start = Instant::now();
    let looks = Arc::new(AtomicU32::new(0));
    let counts = looks.clone();
    let steps = move || start + Duration::from_millis(500) * counts.fetch_add(1, SeqCst);
    let mut go = Go::with(beside(&computer).with_clock(steps));
    go.say(HELLO.as_bytes());
    assert_eq!(code(&go.hears()), "other_copy");
    assert!(looks.load(SeqCst) >= 20);
    assert_eq!(computer.lists(), 0);
    drop(other);
    go.say(HELLO.as_bytes());
    assert!(go.hears()["result"].is_object());
}

#[test]
fn the_name_is_kept_until_the_program_ends() {
    let computer = Computer::new(&[]);
    let mut go = Go::with(beside(&computer));
    go.say(HELLO.as_bytes());
    go.hears();
    assert!(computer.start_a_program(NAME).is_err());
    go.say(STOP.as_bytes());
    go.hears();
    go.ended();
    assert!(computer.start_a_program(NAME).is_ok());
}

#[test]
fn a_system_without_devices_answers_hello_and_says_why_none_is_found() {
    let none = hid::NotAlone::Failed(hid::Failure::NotSupported);
    let mut go = Go::with(Program::new(move || Err(none.into())));
    go.say(HELLO.as_bytes());
    assert!(go.hears()["result"].is_object());
    let log = go.hears();
    assert_eq!(log["data"]["level"], "warning");
    let text = log["data"]["text"].as_str().unwrap();
    assert!(
        text.starts_with("no devices can be found, because"),
        "{text}"
    );
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["result"]["units"], 0);
}

#[test]
fn a_stop_ends_the_wait_for_the_other_copy() {
    let computer = Computer::new(&[]);
    let _other = computer.start_a_program(NAME).unwrap();
    let alive = Arc::new(());
    let (held, taking) = (alive.clone(), computer.clone());
    let mut go = Go::with(Program::new(move || {
        let _alive = &held;
        taking.start_a_program(NAME).map_err(NotAlone::from)
    }));
    go.say(HELLO.as_bytes());
    go.say(STOP.as_bytes());
    assert_eq!(code(&go.hears()), "stopping");
    assert_eq!(go.hears()["id"], 3);
    go.ended();
    until("the wait is over", || Arc::strong_count(&alive) == 1);
}

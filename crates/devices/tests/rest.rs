// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::{Duration, Instant};

use common::bench::{Bench, colors};
use common::{code, until};
use devices::Ended;
use serde_json::json;
use sim::razer::{KEYBOARD, keyboard};
use sim::{Fault, Pretend};

const U1: (&str, u64) = ("u1", 1);
const FRAME: usize = 9;

fn one(keyboard: &Pretend) -> &[Pretend] {
    std::slice::from_ref(keyboard)
}

#[test]
fn after_the_answer_to_sleep_nothing_is_sent_and_a_wake_lights_the_device_again() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let id = bench.tells_all("sleep");
    assert_eq!(bench.answer(id)["result"], json!({}));
    let sent = keyboard.sent().len();
    assert_eq!(keyboard.open_handles(), 0);
    let id = bench.apply(U1, colors(2));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    bench.later(Duration::from_secs(9));
    assert_eq!(keyboard.sent().len(), sent);
    let id = bench.tells_all("wake");
    bench.answer(id);
    bench.ready("u1", Some(2));
    assert_eq!(keyboard.sent().len(), sent + 1 + FRAME);
}

#[test]
fn a_frame_under_way_is_cut_by_a_sleep_and_made_again_after_it() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let sent = keyboard.sent().len();
    let apply = bench.apply(U1, colors(2));
    until("the frame has begun", || keyboard.sent().len() > sent);
    let id = bench.tells_all("sleep");
    assert_eq!(code(&bench.answer(apply)), "not_allowed");
    assert_eq!(bench.answer(id)["result"], json!({}));
    let cut = keyboard.sent().len();
    assert!(cut < sent + FRAME, "{cut}");
    bench.later(Duration::from_secs(5));
    assert_eq!(keyboard.sent().len(), cut);
    bench.tells_all("wake");
    bench.ready("u1", Some(2));
}

#[test]
fn a_long_gap_in_the_clock_is_a_wake() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let sent = keyboard.sent().len();
    bench.jumps(Duration::from_secs(3600));
    bench.state("u1", "opening");
    bench.ready("u1", Some(1));
    assert_eq!(keyboard.sent().len(), sent + 1 + FRAME);
    let id = bench.tells_all("wake");
    bench.answer(id);
    bench.ready("u1", Some(1));
    bench.settled();
    assert_eq!(keyboard.sent().len(), sent + 1 + FRAME);
}

#[test]
fn each_device_in_use_sends_its_status_after_a_wake_also_when_it_can_do_nothing() {
    let (wrong, paused) = (sim::razer::mouse([1, 2]), keyboard([1, 3]));
    wrong.answers(|question| sim::razer::answer(question, 5, &[]));
    let mut bench = Bench::new(&[wrong, paused]);
    bench.found();
    bench.found();
    bench.uses(U1);
    bench.state("u1", "refused");
    bench.uses(("u2", 2));
    let id = bench.tells("pause", ("u2", 2));
    bench.answer(id);
    for _ in 0..2 {
        let id = bench.tells_all("sleep");
        bench.answer(id);
        let id = bench.tells_all("wake");
        bench.answer(id);
        let first = bench.wait_for("status", |line| line["event"] == "status");
        assert_eq!(first["unit"], "u1");
        bench.state("u2", "paused");
    }
    bench.state("u1", "refused");
}

#[test]
fn a_sleep_does_not_wait_for_a_device_that_hangs() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let steps = keyboard.steps();
    keyboard.fault_at(steps + 2, Fault::CancelNeverEnds);
    bench.apply(U1, colors(2));
    until("it hangs", || keyboard.steps() == steps + 3);
    let id = bench.tells_all("sleep");
    bench.settled();
    bench.later(Duration::from_millis(1200));
    assert_eq!(code(&bench.answer(id)), "no_answer");
    keyboard.let_go();
    until("it is closed", || keyboard.open_handles() == 0);
    bench.settled();
    assert_eq!(keyboard.steps(), steps + 3);
    bench.tells_all("wake");
    bench.ready("u1", Some(2));
}

#[test]
fn a_device_that_is_used_during_a_sleep_opens_after_it() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    let id = bench.tells_all("sleep");
    bench.answer(id);
    bench.uses(U1);
    bench.later(Duration::from_secs(3));
    assert_eq!((keyboard.steps(), keyboard.open_handles()), (0, 0));
    bench.tells_all("wake");
    bench.ready("u1", None);
}

#[test]
fn a_paused_device_is_let_go_and_lit_with_the_last_settings_afterward() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let id = bench.tells("pause", U1);
    bench.state("u1", "paused");
    assert_eq!(bench.answer(id)["result"], json!({}));
    assert_eq!(keyboard.open_handles(), 0);
    assert!(bench.is_free(KEYBOARD));
    let sent = keyboard.sent().len();
    let id = bench.apply(U1, colors(2));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    let id = bench.tells("pause", U1);
    assert_eq!(bench.answer(id)["result"], json!({}));
    let ids = [bench.tells_all("sleep"), bench.tells_all("wake")];
    bench.answer(ids[1]);
    bench.later(Duration::from_secs(9));
    assert_eq!(keyboard.sent().len(), sent);
    let id = bench.tells("resume", U1);
    assert_eq!(bench.answer(id)["result"], json!({}));
    bench.ready("u1", Some(2));
    let id = bench.tells("resume", U1);
    assert_eq!(bench.answer(id)["result"], json!({}));
}

#[test]
fn a_frame_under_way_is_cut_by_a_release_and_nothing_follows() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let sent = keyboard.sent().len();
    let apply = bench.apply(U1, colors(2));
    until("the frame has begun", || keyboard.sent().len() > sent);
    let id = bench.tells("release", U1);
    assert_eq!(code(&bench.answer(apply)), "stopping");
    assert_eq!(bench.answer(id)["result"], json!({}));
    let cut = keyboard.sent().len();
    assert!(cut < sent + FRAME, "{cut}");
    bench.later(Duration::from_secs(5));
    assert_eq!(keyboard.sent().len(), cut);
}

#[test]
fn the_program_ends_at_once_in_every_state() {
    let states = [
        "found", "ready", "held", "silent", "refused", "paused", "asleep", "lights", "lists",
    ];
    for (state, stops) in states.into_iter().flat_map(|s| [(s, true), (s, false)]) {
        let keyboard = keyboard([1, 3]);
        if state == "refused" {
            keyboard.answers(|question| sim::razer::answer(question, 5, &[]));
        }
        if state == "silent" {
            keyboard.fault_at(0, Fault::NoAnswer);
        }
        let mut bench = Bench::new(one(&keyboard));
        bench.found();
        if state == "held" {
            bench.computer.starts("RazerAppEngine.exe");
        }
        if state != "found" {
            bench.uses(U1);
        }
        match state {
            "found" => {}
            "held" | "silent" | "refused" => {
                bench.state("u1", state);
            }
            _ => {
                bench.ready("u1", None);
            }
        }
        match state {
            "paused" => {
                let id = bench.tells("pause", U1);
                bench.answer(id);
            }
            "asleep" => {
                let id = bench.tells_all("sleep");
                bench.answer(id);
            }
            "lights" => {
                bench.apply(U1, colors(1));
                until("the frame has begun", || keyboard.sent().len() > 1);
            }
            "lists" => {
                bench.computer.list_hangs(true);
                bench.tells_all("devices_changed");
                bench.settled();
            }
            _ => {}
        }
        let start = Instant::now();
        if stops {
            bench.call("stop", None, json!({"why": "quit"}));
        } else {
            bench.go.close();
        }
        if state == "lists" {
            bench.settled();
            bench.passes(Duration::from_secs(1));
        }
        let ended = if stops { Ended::Stopped } else { Ended::Closed };
        assert_eq!(bench.go.ended(), ended, "{state}");
        assert!(start.elapsed() < Duration::from_secs(1), "{state}");
        assert_eq!(keyboard.open_handles(), 0, "{state}");
        assert!(bench.is_free(KEYBOARD), "{state}");
        bench.computer.list_hangs(false);
    }
}

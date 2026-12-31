// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::Duration;

use common::bench::{Bench, colors};
use common::toy::{SAVE, TOY, Toy};
use common::{code, until};
use devices::{Ended, Halt, What};
use serde_json::{Value, json};
use sim::razer::keyboard;

const U1: (&str, u64) = ("u1", 1);

fn bench() -> Bench {
    let mut bench = Bench::new(&[Toy::plug(), keyboard([1, 3])]);
    bench.found();
    bench.found();
    bench.uses(U1);
    bench.ready("u1", None);
    bench
}

fn writing() -> (Bench, u64) {
    let mut bench = bench();
    bench.toy.hangs_in("save");
    let id = bench.save(U1, 1);
    until("it writes", || bench.toy.did().last().unwrap() == "save 1");
    (bench, id)
}

fn only_wrote(bench: &Bench) {
    until("the device is let go after one write", || {
        bench.toy.did() == ["open", "save 1", "drop"]
    });
}

fn critical(bench: &mut Bench) -> u64 {
    bench.alive()["critical_ms"].as_u64().unwrap()
}

#[test]
fn a_save_that_worked_is_what_the_device_has() {
    let mut bench = bench();
    let id = bench.save(U1, 4);
    assert_eq!(bench.answer(id)["result"], json!({"outcome": "stored"}));
    let id = bench.save(U1, 4);
    bench.ready("u1", Some(4));
    bench.answer(id);
    let old = bench.apply(U1, colors(3));
    assert_eq!(code(&bench.answer(old)), "bad_args");
    assert_eq!(bench.toy.did(), ["open", "save 4", "save 4"]);
}

#[test]
fn critical_ms_counts_the_running_write_and_each_that_waits() {
    let mut bench = bench();
    assert_eq!(critical(&mut bench), 0);
    let takes = u64::try_from(SAVE.as_millis()).unwrap();
    bench.toy.hangs_in("save");
    let ids: Vec<u64> = (1..=3).map(|rev| bench.save(U1, rev)).collect();
    until("it writes", || bench.toy.did().last().unwrap() == "save 1");
    assert_eq!(critical(&mut bench), 3 * takes);
    bench.later(Duration::from_secs(5));
    assert_eq!(critical(&mut bench), 3 * takes - 5000);
    bench.later(SAVE);
    assert_eq!(critical(&mut bench), 2 * takes + 3000);
    bench.toy.goes_on();
    for id in ids {
        assert!(bench.answer(id)["result"].is_object());
    }
    assert_eq!(critical(&mut bench), 0);
}

#[test]
fn a_write_is_not_called_silent_and_an_apply_follows_it() {
    let (mut bench, save) = writing();
    let apply = bench.apply(U1, colors(2));
    bench.later(Duration::from_secs(5));
    let more = bench.apply(U1, colors(3));
    assert!(bench.answer(apply)["result"].is_object());
    bench.toy.goes_on();
    assert!(bench.answer(save)["result"].is_object());
    bench.ready("u1", Some(3));
    bench.answer(more);
    assert_eq!(bench.toy.did(), ["open", "save 1", "show 3"]);
}

#[test]
fn a_save_that_waited_too_long_is_never_started() {
    let (mut bench, first) = writing();
    let wanted = json!({"rev": 2, "parts": []}).to_string();
    let line =
        format!(r#"{{"id":99,"call":"save","unit":"u1","gen":1,"within":2000,"args":{wanted}}}"#);
    bench.go.say(line.as_bytes());
    bench.settled();
    bench.later(Duration::from_secs(2));
    assert_eq!(code(&bench.answer(99)), "too_late");
    bench.toy.goes_on();
    bench.answer(first);
    bench.settled();
    assert_eq!(bench.toy.did(), ["open", "save 1"]);
}

#[test]
fn a_write_that_was_begun_is_finished_before_a_stop_and_the_next_is_not_begun() {
    let (mut bench, first) = writing();
    let second = bench.save(U1, 2);
    let stop = bench.call("stop", None, json!({"why": "quit"}));
    assert_eq!(code(&bench.answer(second)), "stopping");
    bench.go.close();
    bench.later(Duration::from_secs(10));
    assert_eq!(bench.toy.did(), ["open", "save 1"]);
    bench.toy.goes_on();
    let answer = bench.answer(first);
    assert_eq!(answer["result"], json!({"outcome": "stored"}));
    assert!(bench.answer(stop)["result"].is_object());
    assert_eq!(bench.go.ended(), Ended::Stopped);
    only_wrote(&bench);
}

#[test]
fn during_the_last_write_a_ping_is_answered_and_other_calls_are_not() {
    let (mut bench, _) = writing();
    bench.call("stop", None, json!({"why": "quit"}));
    assert_eq!(critical(&mut bench), 20_000);
    let id = bench.tells("use", ("u2", 2));
    assert_eq!(code(&bench.answer(id)), "stopping");
    bench.toy.goes_on();
    assert_eq!(bench.go.ended(), Ended::Stopped);
}

#[test]
fn a_write_that_was_begun_is_finished_when_the_input_closes() {
    let (mut bench, save) = writing();
    bench.go.close();
    bench.later(Duration::from_secs(10));
    assert_eq!(bench.go.ended_within(Duration::from_millis(100)), None);
    bench.toy.goes_on();
    let answer = bench.answer(save);
    assert_eq!(answer["result"], json!({"outcome": "stored"}));
    assert_eq!(bench.go.ended(), Ended::Closed);
    only_wrote(&bench);
}

#[test]
fn a_write_that_was_begun_is_finished_when_the_program_fails() {
    let (mut bench, save) = writing();
    bench.breaks();
    let fault = bench.wait_for("fault", |line| line["event"] == "fault");
    assert_eq!(fault["data"]["thread"], "router");
    assert!(bench.go.ended_within(Duration::from_millis(100)).is_none());
    bench.toy.goes_on();
    let answer = bench.answer(save);
    assert_eq!(answer["result"], json!({"outcome": "stored"}));
    assert!(matches!(bench.go.ended(), Ended::Failed(_)));
    assert_eq!(bench.toy.did()[..2], ["open", "save 1"]);
}

#[test]
fn a_thread_that_breaks_in_a_write_does_not_keep_a_program_that_fails() {
    let (mut bench, save) = writing();
    bench.toy.panics_in("save");
    bench.breaks();
    bench.wait_for("fault", |line| line["event"] == "fault");
    bench.toy.goes_on();
    assert_eq!(bench.answer(save)["result"], json!({"outcome": "unknown"}));
    assert!(matches!(bench.go.ended(), Ended::Failed(_)));
}

#[test]
fn a_write_that_never_ends_is_unknown_after_180_seconds_and_the_program_ends() {
    for stops in [true, false] {
        let (mut bench, save) = writing();
        let until = SAVE * 9;
        bench.later(Duration::from_secs(10));
        let stop = bench.call("ping", None, json!({}));
        bench.answer(stop);
        let stop = if stops {
            Some(bench.call("stop", None, json!({"why": "quit"})))
        } else {
            bench.go.close();
            None
        };
        bench.state("u1", "stopping");
        bench.later(until - Duration::from_secs(12));
        let early = bench.go.ended_within(Duration::from_millis(20));
        assert_eq!(early, None);
        bench.passes(Duration::from_secs(3));
        let answer = bench.answer(save);
        assert_eq!(answer["result"], json!({"outcome": "unknown"}));
        if let Some(stop) = stop {
            assert!(bench.answer(stop)["result"].is_object());
        }
        let ended = bench.go.ended();
        assert_eq!(ended, if stops { Ended::Stopped } else { Ended::Closed });
        bench.toy.goes_on();
    }
}

#[test]
fn an_unplugged_device_keeps_its_write_and_its_handle_until_it_is_over() {
    let toy = Toy::plug();
    let mut bench = Bench::new(std::slice::from_ref(&toy));
    bench.found();
    bench.uses(U1);
    bench.ready("u1", None);
    bench.toy.hangs_in("save");
    let save = bench.save(U1, 1);
    until("it writes", || bench.toy.did().last().unwrap() == "save 1");
    toy.unplug();
    bench.tells_all("devices_changed");
    bench.gone("u1");
    assert!(critical(&mut bench) > 19_000);
    let sleep = bench.tells_all("sleep");
    bench.alive();
    bench.later(Duration::from_millis(1200));
    assert_eq!(code(&bench.answer(sleep)), "no_answer");
    bench.toy.goes_on();
    let answer = bench.answer(save);
    assert_eq!(answer["result"], json!({"outcome": "stored"}));
    let sleep = bench.tells_all("sleep");
    assert!(bench.answer(sleep)["result"].is_object());
    assert_eq!(critical(&mut bench), 0);
}

#[test]
fn a_release_during_a_write_closes_the_device_after_it() {
    let (mut bench, save) = writing();
    let id = bench.tells("release", U1);
    bench.later(Duration::from_secs(2));
    assert!(!bench.is_free(TOY));
    bench.toy.goes_on();
    assert!(bench.answer(save)["result"].is_object());
    assert!(bench.answer(id)["result"].is_object());
    assert!(bench.is_free(TOY));
}

#[test]
fn a_save_is_refused_while_the_device_is_not_ready() {
    let mut bench = bench();
    let silent = Halt {
        what: What::Silent,
        why: "a test".into(),
    };
    bench.toy.halts_in("show", silent);
    bench.apply(U1, colors(1));
    bench.state("u1", "silent");
    let id = bench.save(U1, 2);
    assert_eq!(code(&bench.answer(id)), "no_answer");
    let id = bench.tells("pause", U1);
    bench.answer(id);
    let id = bench.save(U1, 2);
    assert_eq!(code(&bench.answer(id)), "not_allowed");
}

fn fault(bench: &mut Bench) -> Value {
    bench.wait_for("fault", |line| line["event"] == "fault")
}

#[test]
fn a_thread_that_fails_is_a_fault_and_the_device_opens_once_more_by_itself() {
    let mut bench = bench();
    bench.apply(U1, colors(1));
    bench.ready("u1", Some(1));
    bench.toy.panics_in("show");
    let id = bench.apply(U1, colors(2));
    let broke = fault(&mut bench);
    assert_eq!((&broke["unit"], &broke["gen"]), (&json!("u1"), &json!(1)));
    let data = json!({"thread": "device", "detail": "the toy broke in show"});
    assert_eq!(broke["data"], data);
    assert_eq!(code(&bench.answer(id)), "failed");
    bench.ready("u1", Some(2));

    bench.later(Duration::from_secs(100));
    bench.toy.panics_in("show");
    bench.apply(U1, colors(3));
    fault(&mut bench);
    bench.state("u1", "failed");
    let did = bench.toy.did().len();
    let id = bench.apply(U1, colors(4));
    assert_eq!(code(&bench.answer(id)), "failed");
    for name in ["sleep", "wake", "devices_changed"] {
        let id = bench.tells_all(name);
        bench.answer(id);
    }
    bench.later(Duration::from_secs(60));
    assert_eq!(bench.toy.did().len(), did);

    let id = bench.tells("release", U1);
    bench.answer(id);
    bench.uses(("u1", 2));
    bench.ready("u1", None);
}

#[test]
fn a_second_fault_after_ten_minutes_counts_as_the_first() {
    let mut bench = bench();
    for rev in 1..=2 {
        bench.toy.panics_in("show");
        bench.apply(U1, colors(rev));
        fault(&mut bench);
        bench.ready("u1", Some(rev));
        bench.jumps(Duration::from_secs(601));
        bench.ready("u1", Some(rev));
    }
}

#[test]
fn a_thread_that_fails_during_a_write_is_not_started_again() {
    let mut bench = bench();
    bench.toy.panics_in("save");
    let id = bench.save(U1, 1);
    fault(&mut bench);
    assert_eq!(bench.answer(id)["result"], json!({"outcome": "unknown"}));
    let id = bench.tells("release", U1);
    bench.answer(id);
    assert_eq!(bench.toy.did(), ["open", "save 1", "drop"]);
}

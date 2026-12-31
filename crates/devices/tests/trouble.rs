// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::io::{self, Read, Write, pipe};
use std::sync::atomic::{AtomicU32, AtomicUsize, Ordering::Relaxed};
use std::sync::mpsc::{Receiver, channel};
use std::sync::{Arc, Mutex};
use std::thread::current;
use std::time::{Duration, Instant};

use common::{Go, HELLO, LONG, STOP, code, ended, ping, values, without_devices};
use devices::{Ended, NotAlone, Program, run};
use sim::Computer;

struct Panics;

impl Read for Panics {
    fn read(&mut self, _: &mut [u8]) -> io::Result<usize> {
        panic!("reading went wrong")
    }
}

impl Write for Panics {
    fn write(&mut self, _: &[u8]) -> io::Result<usize> {
        panic!("writing went wrong")
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

struct Waits(Arc<Mutex<Receiver<()>>>);

impl Write for Waits {
    fn write(&mut self, _: &[u8]) -> io::Result<usize> {
        let _ = self.0.lock().unwrap().recv();
        Err(io::ErrorKind::BrokenPipe.into())
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

fn failed(ended: &Ended) -> &str {
    let Ended::Failed(why) = ended else {
        panic!("{ended:?}");
    };
    why
}

#[test]
fn a_panic_in_the_reader_is_a_fault_and_ends_the_program() {
    let (from, output) = pipe().unwrap();
    let heard = values(from);
    let ended = ended(move || run(without_devices(), Panics, output));
    let fault = heard.recv_timeout(LONG).unwrap();
    assert_eq!(fault["event"], "fault");
    assert_eq!(fault["data"]["thread"], "reader");
    assert_eq!(fault["data"]["detail"], "reading went wrong");
    assert!(failed(&ended.recv_timeout(LONG).unwrap()).contains("reading went wrong"));
}

#[test]
fn a_panic_in_the_writer_ends_the_program() {
    let (input, mut to) = pipe().unwrap();
    let ended = ended(move || run(without_devices(), input, Panics));
    writeln!(to, "{HELLO}").unwrap();
    assert!(failed(&ended.recv_timeout(LONG).unwrap()).contains("writing went wrong"));
}

#[test]
fn a_panic_in_the_router_is_a_fault_and_ends_the_program() {
    let program = without_devices().with_clock(|| {
        assert_eq!(current().name(), Some("reader"), "the clock went wrong");
        Instant::now()
    });
    let mut go = Go::with(program);
    go.say(HELLO.as_bytes());
    let fault = go.hears();
    assert_eq!(fault["event"], "fault");
    assert_eq!(fault["data"]["thread"], "router");
    assert!(failed(&go.ended()).contains("the clock went wrong"));
}

#[test]
fn a_reader_of_ours_that_went_away_ends_the_program() {
    let (input, mut to) = pipe().unwrap();
    let (from, output) = pipe().unwrap();
    drop(from);
    let ended = ended(move || run(without_devices(), input, output));
    writeln!(to, "{HELLO}").unwrap();
    failed(&ended.recv_timeout(LONG).unwrap());
}

#[test]
fn somebody_who_never_reads_does_not_keep_the_program_alive() {
    let (_keep, wait) = channel();
    let output = Waits(Arc::new(Mutex::new(wait)));
    let (input, mut to) = pipe().unwrap();
    let ended = ended(move || run(without_devices(), input, output));
    writeln!(to, "{HELLO}\n{STOP}").unwrap();
    assert!(matches!(ended.recv_timeout(LONG).unwrap(), Ended::Stopped));
}

#[test]
fn answers_that_nobody_reads_do_not_pile_up_without_an_end() {
    let (_keep, wait) = channel();
    let output = Waits(Arc::new(Mutex::new(wait)));
    let (input, mut to) = pipe().unwrap();
    let ended = ended(move || run(without_devices(), input, output));
    writeln!(to, "{HELLO}").unwrap();
    while writeln!(to, "{}", ping(2)).is_ok() {}
    failed(&ended.recv_timeout(LONG).unwrap());
}

#[test]
fn a_call_whose_time_is_over_is_not_started_but_a_stop_always_is() {
    let start = Instant::now();
    let looks = AtomicU32::new(0);
    let late = move || start + Duration::from_secs(60) * looks.fetch_add(1, Relaxed);
    let mut go = Go::with(without_devices().with_clock(late));
    go.say(HELLO.as_bytes());
    assert_eq!(code(&go.hears()), "too_late");
    go.say(STOP.as_bytes());
    assert_eq!(go.hears()["result"], serde_json::json!({}));
    assert!(matches!(go.ended(), Ended::Stopped));
}

#[test]
fn a_claim_that_fails_is_said_in_the_answer_to_hello_and_a_later_hello_may_work() {
    let tries = AtomicUsize::new(1);
    let program = Program::new(move || match tries.fetch_add(1, Relaxed) {
        1 => Err(NotAlone::Failed("no such thing".into())),
        2 => panic!("the claim went wrong"),
        _ => Ok(Computer::with(&[])),
    });
    let mut go = Go::with(program);
    for wanted in ["failed", "failed", ""] {
        go.say(HELLO.as_bytes());
        assert_eq!(code(&go.hears()), wanted);
    }
}

#[test]
fn a_stop_ends_the_wait_to_be_alone_and_hello_is_answered_too() {
    let (_keep, wait) = channel::<()>();
    let wait = Mutex::new(wait);
    let program = Program::new(move || {
        let _ = wait.lock().unwrap().recv();
        Ok(Computer::with(&[]))
    });
    let mut go = Go::with(program);
    go.say(HELLO.as_bytes());
    go.say(ping(2).as_bytes());
    assert_eq!(code(&go.hears()), "not_allowed");
    go.say(STOP.as_bytes());
    let hello = go.hears();
    assert_eq!((&hello["id"], code(&hello)), (&1.into(), "stopping"));
    assert_eq!(go.hears()["id"], 3);
    assert!(matches!(go.ended(), Ended::Stopped));
}

#[test]
fn the_log_has_at_most_20_lines_in_a_second_and_says_how_many_are_missing() {
    let start = Instant::now();
    let now = Arc::new(Mutex::new(start));
    let clock = Arc::clone(&now);
    let mut go = Go::with(without_devices().with_clock(move || *clock.lock().unwrap()));
    go.say(HELLO.as_bytes());
    go.hears();
    for _ in 0..25 {
        go.say(br#"{"id":77,"result":{}}"#);
    }
    for _ in 0..20 {
        assert_eq!(go.hears()["event"], "log");
    }
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["id"], 2);
    *now.lock().unwrap() = start + Duration::from_secs(1);
    go.say(br#"{"id":77,"result":{}}"#);
    let text = go.hears()["data"]["text"].to_string();
    assert!(
        text.contains("5 lines before this one were left out"),
        "{text}"
    );
}

#[test]
fn a_line_below_the_wanted_level_is_not_sent() {
    let mut go = Go::with(without_devices());
    go.say(HELLO.replace("info", "error").as_bytes());
    go.hears();
    go.say(br#"{"id":77,"result":{}}"#);
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["id"], 2);
}

#[test]
fn with_echo_every_ping_gets_one_numbered_press() {
    let mut go = Go::with(without_devices().with_echo());
    go.say(HELLO.as_bytes());
    go.hears();
    for n in 1..=100 {
        go.say(ping(n + 1).as_bytes());
        let (one, other) = (go.hears(), go.hears());
        let (press, answer) = if one["event"] == "press" {
            (one, other)
        } else {
            (other, one)
        };
        assert_eq!(answer["result"]["units"], 1);
        assert_eq!(press["unit"], "u1");
        assert_eq!(press["n"], n);
        assert_eq!(press["data"]["down"], n % 2 == 1);
    }
}

#[test]
fn a_press_above_200_in_a_second_is_left_out_with_its_number() {
    let now = Instant::now();
    let mut go = Go::with(without_devices().with_echo().with_clock(move || now));
    go.say(HELLO.as_bytes());
    go.hears();
    let mut presses = 0;
    for n in 1..=200 {
        go.say(ping(n + 1).as_bytes());
        for _ in 0..2 {
            presses += usize::from(go.hears()["event"] == "press");
        }
    }
    assert_eq!(presses, 200);
    go.say(ping(202).as_bytes());
    let heard = [go.hears(), go.hears(), go.hears()];
    let status = heard.iter().find(|line| line["event"] == "status");
    assert_eq!(status.unwrap()["n"], 202);
    assert!(heard.iter().any(|line| line["event"] == "log"));
}

// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use std::time::{Duration, Instant};

use common::talk::{RED, exchanges, open, open_on, open_with, writing};
use common::{BASILISK, BLACKWIDOW, packets, printed};
use family_razer::{Heard, May, Session, Trouble, Wrong};
use hid::{Packet, ReadOnly, ReadWrite, SendError, Stop};
use model::UsbId;
use sim::razer::{KEYBOARD, MOUSE, busy, keyboard, mouse, nothing_yet};
use sim::{Computer, Early, Pretend, Until};

const EVERY: [Early; 3] = [
    Early::Says(nothing_yet),
    Early::Says(busy),
    Early::AnswerBefore,
];
const LIMIT: Duration = Duration::from_millis(100);
const TRIES: usize = 5;

fn devices() -> [(Pretend, UsbId, Vec<Packet>); 2] {
    [
        (mouse([1, 2]), MOUSE, packets(&printed(BASILISK, "read"))),
        (
            keyboard([1, 3]),
            KEYBOARD,
            packets(&printed(BLACKWIDOW, "read")),
        ),
    ]
}

fn asked_before(pretend: &Pretend, usb: UsbId) -> (Session<ReadOnly>, usize) {
    let mut session = open(pretend, usb);
    session.information().expect("answers");
    drop(session);
    (open(pretend, usb), pretend.sent().len())
}

fn colored(mouse: &Pretend) -> Session<ReadWrite> {
    writing(mouse, MOUSE, &Stop::new()).0
}

#[test]
fn a_late_answer_to_any_question_is_read_again_and_nothing_is_sent_again() {
    for early in EVERY {
        for (pretend, usb, asked) in devices() {
            for question in 0..asked.len() {
                let (mut session, before) = asked_before(&pretend, usb);
                pretend.late_at(before + question, Until::Reads(2), early);
                let steps = pretend.steps();
                assert_eq!(session.information(), Ok(()), "{early:?} {question}");
                assert_eq!(pretend.sent()[before..], asked);
                assert_eq!(session.answers().len(), asked.len());
                assert_eq!(pretend.steps(), steps + 2 * asked.len() + 2);
            }
        }
    }
}

#[test]
fn a_late_answer_to_any_packet_of_a_color_is_read_again_and_nothing_is_sent_again() {
    let red = &packets(&printed(BASILISK, "color"))[8..10];
    for early in EVERY {
        for packet in 0..4 {
            let mouse = mouse([1, 2]);
            mouse.late_at(1 + packet, Until::Reads(2), early);
            let mut session = colored(&mouse);
            for _ in 0..2 {
                assert_eq!(
                    session.show(&[("wheel", RED)]),
                    Ok(()),
                    "{early:?} {packet}"
                );
            }
            assert_eq!(mouse.sent()[1..], [red, red].concat());
            assert_eq!(mouse.steps(), 2 * 5 + 2);
        }
    }
}

#[test]
fn a_device_that_takes_as_long_as_the_slowest_known_ones_is_heard() {
    for wait in [31, 60] {
        for early in EVERY {
            let mouse = mouse([1, 2]);
            let (mut session, before) = asked_before(&mouse, MOUSE);
            mouse.late(Until::Passed(Duration::from_millis(wait)), early);
            assert_eq!(session.information(), Ok(()), "{early:?} {wait}");
            assert_eq!(mouse.sent().len(), before + 8);
            drop(session);
            let mut session = colored(&mouse);
            assert_eq!(session.show(&[("logo", RED)]), Ok(()));
            assert_eq!(mouse.sent().len(), before + 8 + 1 + 2);
        }
    }
}

#[test]
fn the_wait_starts_after_the_packet_however_long_the_list_of_programs_takes() {
    for early in EVERY {
        let mouse = mouse([1, 2]);
        let computer = Computer::new(std::slice::from_ref(&mouse));
        computer.programs_take(LIMIT + LIMIT / 2);
        let (mut session, _) = open_on(&computer.devices(), MOUSE, &Stop::new());
        session.firmware().expect("a firmware");
        mouse.late(Until::Passed(LIMIT / 2), early);
        assert_eq!(session.information(), Ok(()), "{early:?}");
        assert_eq!(mouse.sent().len(), 8);
        let May::Write(mut session) = session.unlock() else {
            panic!("still read only");
        };
        assert_eq!(session.show(&[("logo", RED)]), Ok(()), "{early:?}");
        assert_eq!(mouse.sent().len(), 8 + 2);
    }
}

#[test]
fn a_question_that_stays_without_its_answer_ends_the_session_at_the_limit() {
    for (early, why) in [
        (Early::Says(nothing_yet), Wrong::Status(0)),
        (Early::AnswerBefore, Wrong::AnotherQuestion),
    ] {
        for question in 0..8 {
            let mouse = mouse([1, 2]);
            let (mut session, before) = asked_before(&mouse, MOUSE);
            mouse.late_at(before + question, Until::Never, early);
            let start = Instant::now();
            let ended = Err(Trouble::Answer(why));
            assert_eq!(session.information(), ended, "{early:?} {question}");
            assert!(start.elapsed() >= LIMIT);
            let steps = mouse.steps();
            let read_often = 2 * (before + question) + 1 + 2;
            let most = 2 * (before + question) + 1 + 11;
            assert!((read_often..=most).contains(&steps), "{steps}");
            assert_eq!(session.information(), ended);
            assert_eq!(mouse.sent().len(), before + question + 1);
            assert_eq!(mouse.steps(), steps);
        }
    }
}

#[test]
fn a_question_is_asked_again_only_when_the_device_stays_busy() {
    for question in 0..5 {
        let keyboard = keyboard([1, 3]);
        let mut session = open(&keyboard, KEYBOARD);
        for again in 0..TRIES {
            keyboard.late_at(question + again, Until::Never, Early::Says(busy));
        }
        let start = Instant::now();
        let ended = Err(Trouble::Answer(Wrong::Busy));
        assert_eq!(session.information(), ended, "{question}");
        assert!(start.elapsed() >= LIMIT * 5);
        assert_eq!(keyboard.sent().len(), question + TRIES);
        assert_eq!(session.answers().len(), question);
    }
}

#[test]
fn a_color_that_stays_without_its_answer_ends_the_session_at_the_limit() {
    for (early, why) in [
        (Early::Says(nothing_yet), Wrong::Status(0)),
        (Early::AnswerBefore, Wrong::AnotherQuestion),
    ] {
        for packet in 0..2 {
            let mouse = mouse([1, 2]);
            mouse.late_at(1 + packet, Until::Never, early);
            let mut session = colored(&mouse);
            let start = Instant::now();
            let ended = Err(Trouble::Answer(why));
            assert_eq!(session.show(&[("logo", RED)]), ended, "{early:?} {packet}");
            assert!(start.elapsed() >= LIMIT);
            assert_eq!(session.show(&[("logo", RED)]), ended);
            assert_eq!(mouse.sent().len(), 1 + packet + 1);
        }
    }
}

#[test]
fn a_color_of_a_mouse_that_stays_busy_counts_as_taken_at_the_limit() {
    let mouse = mouse([1, 2]);
    let mut session = colored(&mouse);
    mouse.late(Until::Never, Early::Says(busy));
    let start = Instant::now();
    assert_eq!(session.show(&[("logo", RED)]), Ok(()));
    assert!(start.elapsed() >= LIMIT * 2);
    assert_eq!(mouse.sent().len(), 3);
}

fn stopped_in_time(early: Early, color: bool) -> bool {
    let mouse = mouse([1, 2]);
    let stop = Stop::new();
    let (mut session, told) = writing(&mouse, MOUSE, &stop);
    mouse.late(Until::Never, early);
    let start = Instant::now();
    let waits = std::thread::spawn(move || {
        if color {
            session.show(&[("logo", RED)])
        } else {
            session.information()
        }
    });
    while mouse.steps() < 4 {
        std::thread::yield_now();
    }
    stop.stop();
    let (in_time, steps) = (start.elapsed() < LIMIT, mouse.steps());
    let ended = waits.join().expect("an end");
    if !in_time {
        return false;
    }
    let stopped = SendError::Stopped;
    assert_eq!(ended, Err(Trouble::Send(stopped.clone())), "{early:?}");
    assert_eq!(mouse.sent().len(), 2);
    assert!(mouse.steps() <= steps + 1);
    assert_eq!(exchanges(&told)[1].heard, Err(stopped));
    true
}

#[test]
fn a_stop_comes_through_while_an_answer_is_late() {
    for early in EVERY {
        for color in [false, true] {
            while !stopped_in_time(early, color) {}
        }
    }
}

#[test]
fn a_packet_is_told_once_with_the_answer_that_came_at_last() {
    let keyboard = keyboard([1, 3]);
    let (mut session, told) = open_with(&keyboard, KEYBOARD, &Stop::new());
    keyboard.late(Until::Reads(2), Early::Says(busy));
    session.information().expect("answers");
    let told = exchanges(&told);
    let sent: Vec<Packet> = told.iter().map(|one| one.packet.clone()).collect();
    assert_eq!(sent, keyboard.sent());
    for one in &told {
        assert!(matches!(one.heard, Ok(Heard::Answer(_))), "{:?}", one.heard);
        let took = one.ended_at.duration_since(one.sent_at).expect("later");
        assert!(took >= Duration::from_millis(30), "{took:?}");
    }
}

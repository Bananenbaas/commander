// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use std::sync::Arc;

use common::talk::{RED, Told, exchanges};
use common::toys;
use family_razer::{Heard, May, Session, Trouble, Wrong};
use hid::{InUse, ReadOnly, SendError, Stop};
use model::UsbId;
use sim::razer::{KEYBOARD, MOUSE, answer, answered, busy, keyboard, mouse, nothing_yet};
use sim::{Computer, Pretend};

const SYNAPSE: &str = "RazerAppEngine.exe";
const TRIES: usize = 5;

type Says = fn(&[u8]) -> Vec<u8>;

const NO_ANSWER_YET: [(Says, Wrong); 2] = [
    (serial_number, Wrong::AnotherQuestion),
    (nothing_yet, Wrong::Status(0)),
];

fn serial_number(question: &[u8]) -> Vec<u8> {
    let mut other = question.to_vec();
    (other[6], other[7], other[8]) = (0x16, 0x00, 0x82);
    answer(&other, 2, b"PM1234H56789")
}

fn starts_synapse_at(pretend: &Pretend, packet: usize, says: Says) -> Computer {
    let computer = Computer::new(std::slice::from_ref(pretend));
    let (starts, mut sent) = (computer.clone(), 0);
    pretend.answers(move |question| {
        sent += 1;
        if sent == packet + 1 {
            starts.starts(SYNAPSE);
            says(question)
        } else {
            answered(question, [1, 2])
        }
    });
    computer
}

fn open(computer: &Computer, usb: UsbId) -> (Session<ReadOnly>, Told) {
    let told = Told::default();
    let into = told.clone();
    let tell = Arc::new(move |news| into.lock().expect("a list").push(news));
    let lease = computer.devices().lease(usb).expect("free");
    let session = Session::open(&toys(), &lease, &Stop::new(), tell).expect("open");
    (session, told)
}

fn in_use() -> Trouble {
    Trouble::Send(SendError::InUse(InUse::Programs(vec!["Razer Synapse"])))
}

#[test]
fn a_program_of_razer_that_starts_during_a_question_only_stops_it() {
    for (says, why) in NO_ANSWER_YET {
        for (pretend, usb, questions) in
            [(mouse([1, 2]), MOUSE, 8), (keyboard([1, 2]), KEYBOARD, 5)]
        {
            for question in 0..questions {
                let before = pretend.sent().len();
                let computer = starts_synapse_at(&pretend, question, says);
                let (mut session, told) = open(&computer, usb);
                for _ in 0..2 {
                    assert_eq!(session.information(), Err(in_use()), "{why:?} {question}");
                }
                assert_eq!(pretend.sent().len(), before + question + 1);
                let heard = exchanges(&told).pop().expect("a packet").heard;
                assert!(matches!(heard, Ok(Heard::Wrong { why: told, .. }) if told == why));
                computer.ends(SYNAPSE);
                assert_eq!(session.information(), Ok(()));
                assert_eq!(session.answers().len(), questions);
                assert_eq!(pretend.sent().len(), before + questions + 1);
            }
        }
    }
}

#[test]
fn a_program_of_razer_that_starts_during_the_last_try_of_a_busy_device_only_stops_it() {
    let keyboard = keyboard([1, 2]);
    let computer = Computer::new(std::slice::from_ref(&keyboard));
    let (starts, mut sent) = (computer.clone(), 0);
    keyboard.answers(move |question| {
        sent += 1;
        if sent == TRIES {
            starts.starts(SYNAPSE);
        }
        if sent > TRIES {
            answered(question, [1, 2])
        } else {
            busy(question)
        }
    });
    let (mut session, _) = open(&computer, KEYBOARD);
    assert_eq!(session.information(), Err(in_use()));
    assert_eq!(keyboard.sent().len(), TRIES);
    computer.ends(SYNAPSE);
    assert_eq!(session.information(), Ok(()));
}

#[test]
fn a_program_of_razer_that_starts_during_a_color_is_named_and_ends_the_session() {
    for (says, why) in NO_ANSWER_YET {
        for packet in 0..2 {
            let mouse = mouse([1, 2]);
            let computer = starts_synapse_at(&mouse, 1 + packet, says);
            let (mut session, _) = open(&computer, MOUSE);
            session.firmware().expect("a firmware");
            let May::Write(mut session) = session.unlock() else {
                panic!("still read only");
            };
            let shown = session.show(&[("logo", RED)]);
            assert_eq!(shown, Err(in_use()), "{why:?} {packet}");
            computer.ends(SYNAPSE);
            assert_eq!(session.show(&[("logo", RED)]), Err(in_use()));
            assert_eq!(mouse.sent().len(), 1 + packet + 1);
        }
    }
}

#[test]
fn an_answer_with_no_program_of_razer_around_keeps_its_own_trouble() {
    for (says, why) in NO_ANSWER_YET {
        let mouse = mouse([1, 2]);
        let computer = Computer::new(std::slice::from_ref(&mouse));
        let (mut session, _) = open(&computer, MOUSE);
        mouse.answers(move |question| match question[8] {
            0x81 => answered(question, [1, 2]),
            _ => says(question),
        });
        let ended = Err(Trouble::Answer(why));
        assert_eq!(session.information(), ended);
        assert_eq!(session.information(), ended);
        assert_eq!(mouse.sent().len(), 2);
    }
}

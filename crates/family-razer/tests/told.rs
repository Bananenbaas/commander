// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, SystemTime};

use common::talk::{RED, devices, exchanges, is_sent, open_with, writing};
use common::toys;
use family_razer::{Heard, May, News, Session, Trouble, Wrong};
use hid::{Packet, Stop};
use sim::Computer;
use sim::razer::{KEYBOARD, answer, answered, keyboard};

#[test]
fn a_no_of_the_device_is_told_with_its_first_bytes_only() {
    for (status, why) in [
        (1, Wrong::Busy),
        (3, Wrong::Failed),
        (4, Wrong::TimedOut),
        (5, Wrong::NotSupported),
        (9, Wrong::Status(9)),
    ] {
        let keyboard = keyboard([1, 3]);
        keyboard.answers(move |question| answer(question, status, b"PM1234H56789"));
        let (mut session, told) = open_with(&keyboard, KEYBOARD, &Stop::new());
        assert_eq!(session.firmware(), Err(Trouble::Answer(why)));
        let start = vec![0, status, 0xff, 0, 0, 0, 2, 0, 0x81];
        let heard = Heard::Wrong {
            why,
            start,
            length: 91,
        };
        assert_eq!(exchanges(&told)[0].heard, Ok(heard));
    }
}

#[test]
fn every_packet_and_answer_is_told() {
    let keyboard = keyboard([1, 3]);
    let (mut session, told) = writing(&keyboard, KEYBOARD, &Stop::new());
    session.information().expect("answers");
    session.show(&[("keys", RED)]).expect("red");
    let told = exchanges(&told);
    let sent: Vec<Packet> = told.iter().map(|one| one.packet.clone()).collect();
    assert_eq!(sent, keyboard.sent());
    for one in &told[..5] {
        let answer = answered(one.packet.bytes(), [1, 3]);
        assert_eq!(one.heard, Ok(Heard::Answer(answer)));
    }
    assert!(told[5..].iter().all(|one| one.heard == Ok(Heard::Nothing)));
}

#[test]
fn what_another_program_asked_is_not_told_on() {
    let keyboard = keyboard([1, 3]);
    let secret = b"PM1234H56789";
    keyboard.answers(move |question| {
        let mut serial = question.to_vec();
        serial[8] = 0x82;
        answer(&serial, 2, secret)
    });
    let (mut session, told) = open_with(&keyboard, KEYBOARD, &Stop::new());
    let wrong = Trouble::Answer(Wrong::AnotherQuestion);
    assert_eq!(session.firmware(), Err(wrong));
    let told = exchanges(&told);
    let start = vec![0, 2, 0xff, 0, 0, 0, 2, 0, 0x82];
    let heard = Heard::Wrong {
        why: Wrong::AnotherQuestion,
        start,
        length: 91,
    };
    assert_eq!(told[0].heard, Ok(heard));
}

#[test]
fn an_exchange_has_the_time_of_its_packet_and_of_its_end() {
    let keyboard = keyboard([1, 3]);
    let before = SystemTime::now();
    let (mut session, told) = writing(&keyboard, KEYBOARD, &Stop::new());
    session.information().expect("answers");
    let mut last = before;
    for one in exchanges(&told) {
        assert!(last <= one.sent_at);
        let took = one.ended_at.duration_since(one.sent_at).expect("later");
        assert!(took >= Duration::from_millis(10), "{took:?}");
        last = one.ended_at;
    }
    assert!(last <= SystemTime::now());
}

#[test]
fn a_packet_that_a_stop_kept_back_is_not_told_as_sent() {
    let keyboard = keyboard([1, 3]);
    let (told, stop) = (Arc::new(AtomicUsize::new(0)), Stop::new());
    let (stops, count) = (stop.clone(), told.clone());
    let tell = Arc::new(move |news| {
        if is_sent(&news) && count.fetch_add(1, Ordering::SeqCst) == 3 {
            stops.stop();
        }
    });
    let lease = devices(&keyboard).lease(KEYBOARD).expect("free");
    let mut session = Session::open(&toys(), &lease, &stop, tell).expect("open");
    session.firmware().expect("a firmware");
    let May::Write(mut session) = session.unlock() else {
        panic!("still read only");
    };
    assert!(session.show(&[("keys", RED)]).is_err());
    assert_eq!((keyboard.sent().len(), told.load(Ordering::SeqCst)), (4, 4));
}

#[test]
fn a_change_is_told_before_its_first_packet_and_not_when_it_is_refused() {
    let keyboard = keyboard([1, 3]);
    let computer = Computer::new(std::slice::from_ref(&keyboard));
    let (seen, device) = (Arc::new(Mutex::new(Vec::new())), keyboard.clone());
    let into = seen.clone();
    let tell = Arc::new(move |news| {
        if news == News::MayChange {
            into.lock().expect("a list").push(device.sent().len());
        }
    });
    let lease = computer.devices().lease(KEYBOARD).expect("free");
    let mut session = Session::open(&toys(), &lease, &Stop::new(), tell).expect("open");
    session.firmware().expect("a firmware");
    let May::Write(mut session) = session.unlock() else {
        panic!("still read only");
    };
    computer.starts("RazerAppEngine.exe");
    assert!(session.show(&[("keys", RED)]).is_err());
    assert_eq!(*seen.lock().expect("a list"), []);
    computer.ends("RazerAppEngine.exe");
    session.show(&[("keys", RED)]).expect("red");
    session.show(&[]).expect("off");
    assert_eq!(*seen.lock().expect("a list"), [1, 10]);
}

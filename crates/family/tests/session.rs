// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod toy;

use family::{Color, Heard, Look, May, Session, Trouble};
use hid::{ReadOnly, ReadWrite};
use sim::Pretend;
use toy::{
    CONNECTED, FIRMWARE, Hub, LIGHT, Wrong, answer, chip_at, hub, open, open_one_that_answers,
};

const RED: Look = Look::One {
    color: Color {
        red: 255,
        green: 0,
        blue: 0,
    },
    brightness: 100,
};

fn commands(hub: &Pretend) -> Vec<u8> {
    hub.sent().iter().map(|packet| packet.bytes()[8]).collect()
}

fn writing(hub: &Pretend) -> Session<Hub, ReadWrite> {
    unlocked(open(hub).0)
}

fn unlocked(mut session: Session<Hub, ReadOnly>) -> Session<Hub, ReadWrite> {
    session.begin().unwrap();
    match session.unlock() {
        May::Write(session) => session,
        May::Read(_) => panic!("still read only"),
    }
}

#[test]
fn a_session_begins_with_what_the_brand_needs_and_asks_it_once() {
    let hub = hub([1, 0, 1]);
    let (mut session, _) = open(&hub);
    assert_eq!(session.firmware(), Ok("1.3".into()));
    assert_eq!(commands(&hub), [FIRMWARE]);
    for _ in 0..2 {
        assert_eq!(session.begin(), Ok("1.3".into()));
        assert_eq!(commands(&hub), [FIRMWARE, CONNECTED]);
    }
}

#[test]
fn without_what_the_brand_needs_nothing_can_be_changed() {
    let (mut session, _) = open(&hub([1, 1, 1]));
    session.firmware().unwrap();
    assert_eq!(session.connected(), None);
    assert!(matches!(session.unlock(), May::Read(_)));
}

#[test]
fn a_wrong_answer_to_what_the_brand_needs_ends_the_session() {
    let hub = hub([1, 1, 1]);
    hub.answers(|question| {
        let mut answer = answer(question, [1, 1, 1]);
        if question[8] == CONNECTED {
            answer[1] = 9;
        }
        answer
    });
    let (mut session, _) = open(&hub);
    let ended = Err(Trouble::Answer(Wrong::Other));
    assert_eq!(session.begin(), ended);
    assert_eq!(session.begin(), ended);
    assert_eq!(hub.sent().len(), 2);
}

#[test]
fn only_a_part_with_something_connected_gets_a_packet() {
    for (connected, there, lit) in [
        ([1, 0, 1], &["one", "three"][..], &[0, 2][..]),
        ([0, 9, 0], &["two"], &[1]),
        ([0, 0, 0], &[], &[]),
    ] {
        let hub = hub(connected);
        let mut session = writing(&hub);
        assert_eq!(session.connected().unwrap(), there);
        let all = ["one", "two", "three"].map(|part| (part, RED));
        assert_eq!(session.show(&all), Ok(()));
        let sent = hub.sent();
        assert!(sent[2..].iter().all(|packet| packet.bytes()[8] == LIGHT));
        let rows: Vec<u8> = sent[2..].iter().map(|packet| packet.bytes()[11]).collect();
        assert_eq!(rows, lit);
        let unknown = session.show(&[("four", RED)]);
        assert_eq!(unknown, Err(Trouble::NoPart("four".into())));
    }
}

#[test]
fn busy_after_a_color_is_a_no_as_long_as_the_brand_does_not_say_otherwise() {
    for (status, shown) in [(2, Ok(())), (1, Err(Trouble::Answer(Wrong::Busy)))] {
        let hub = hub([1, 1, 1]);
        hub.answers(move |question| {
            let mut answer = answer(question, [1, 1, 1]);
            if question[8] == LIGHT {
                answer[1] = status;
            }
            answer
        });
        let mut session = unlocked(open_one_that_answers(&hub).0);
        assert_eq!(session.show(&[("one", RED)]), shown);
        assert_eq!(commands(&hub), [FIRMWARE, CONNECTED, LIGHT]);
    }
}

#[test]
fn what_is_private_is_never_told_wherever_each_answer_has_it() {
    let hub = hub([1, 1, 1]);
    let (mut session, told) = open(&hub);
    session.begin().unwrap();
    for (one, command) in told.lock().unwrap().iter().zip([FIRMWARE, CONNECTED]) {
        let mut expected = answer(one.packet.bytes(), [1, 1, 1]);
        expected[chip_at(command)].fill(0);
        assert_eq!(
            expected[2..7].iter().filter(|&&byte| byte == 0x77).count(),
            1
        );
        assert_eq!(one.heard, Ok(Heard::Answer(expected)));
        assert_eq!(one.private, chip_at(command));
    }
}

#[test]
fn what_is_private_in_the_answer_to_another_question_is_not_told_either() {
    let hub = hub([1, 1, 1]);
    hub.answers(|question| {
        let mut other = question.to_vec();
        other[8] = CONNECTED;
        let mut answer = answer(&other, [1, 1, 1]);
        answer[1] = 0;
        answer
    });
    let (mut session, told) = open(&hub);
    assert_eq!(session.begin(), Err(Trouble::Answer(Wrong::NotYet)));
    let wrong = Heard::Wrong {
        why: Wrong::NotYet,
        start: vec![0, 0, 0x77, 0, 0, 0, 0, 0, CONNECTED],
        length: 91,
    };
    assert_eq!(told.lock().unwrap()[0].heard, Ok(wrong));
}

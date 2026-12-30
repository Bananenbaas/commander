// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used)]

mod common;

use common::with_checksum;
use family_razer::packet::questions;
use family_razer::{Light, Question, QuestionList, Reading, Wrong, read};
use hid::Packet;

fn asked(list: QuestionList, question: Question) -> Packet {
    let all = questions(list);
    let found = all.into_iter().find(|(asked, _)| *asked == question);
    found.expect("a question").1
}

fn answered(list: QuestionList, question: Question, answer: &str) -> Result<Reading, Wrong> {
    let sent = asked(list, question);
    read(question, &sent, with_checksum(answer).bytes())
}

fn mouse(question: Question, answer: &str) -> Result<Reading, Wrong> {
    answered(QuestionList::BasiliskV3, question, answer)
}

fn keyboard(question: Question, answer: &str) -> Result<Reading, Wrong> {
    answered(QuestionList::BlackWidowV4, question, answer)
}

#[test]
fn the_answers_of_the_basilisk_v3_are_read() {
    let brightness = |light| Question::Brightness(light);
    for (question, answer, reading) in [
        (
            Question::Firmware,
            "00 02 1f 00 00 00 02 00 81 01 02",
            Reading::Firmware("1.2".into()),
        ),
        (
            Question::Mode,
            "00 02 1f 00 00 00 02 00 84 03",
            Reading::Mode(3, 0),
        ),
        (
            Question::PollingRate,
            "00 02 1f 00 00 00 01 00 85 01",
            Reading::PollingRate {
                code: 1,
                hertz: Some(1000),
            },
        ),
        (
            Question::Dpi,
            "00 02 1f 00 00 00 07 04 85 00 07 08 07 08",
            Reading::Dpi { x: 1800, y: 1800 },
        ),
        (
            Question::DpiSteps,
            "00 02 ff 00 00 00 26 04 86 01 02 05 01 01 90 01 90 00 00 02 07 08 07 08",
            Reading::DpiSteps {
                active: 2,
                count: 5,
            },
        ),
        (
            brightness(Light::Wheel),
            "00 02 1f 00 00 00 03 0f 84 01 01 ff",
            Reading::Brightness(255),
        ),
        (
            brightness(Light::Logo),
            "00 02 1f 00 00 00 03 0f 84 01 04 ff",
            Reading::Brightness(255),
        ),
    ] {
        assert_eq!(mouse(question, answer), Ok(reading));
    }
    let strip = mouse(
        brightness(Light::Strip),
        "00 03 1f 00 00 00 03 0f 84 01 00 00",
    );
    assert_eq!(strip, Err(Wrong::Failed));
}

#[test]
fn the_answers_of_the_blackwidow_v4_are_read() {
    for (question, answer, reading) in [
        (
            Question::Firmware,
            "00 02 ff 00 00 00 02 00 81 01 03",
            Reading::Firmware("1.3".into()),
        ),
        (
            Question::Mode,
            "00 02 ff 00 00 00 01 00 84 03",
            Reading::Mode(3, 0),
        ),
        (
            Question::Layout,
            "00 02 ff 00 00 00 02 00 86 01 80",
            Reading::Layout(1),
        ),
        (
            Question::FinePollingRate,
            "00 02 1f 00 00 00 02 00 c0 00 02",
            Reading::PollingRate {
                code: 2,
                hertz: Some(4000),
            },
        ),
        (
            Question::Brightness(Light::Keys),
            "00 02 1f 00 00 00 03 0f 84 01 05 ff",
            Reading::Brightness(255),
        ),
    ] {
        assert_eq!(keyboard(question, answer), Ok(reading));
    }
}

#[test]
fn an_unknown_polling_rate_keeps_its_code() {
    let answer = mouse(Question::PollingRate, "00 02 1f 00 00 00 01 00 85 77");
    let expected = Reading::PollingRate {
        code: 0x77,
        hertz: None,
    };
    assert_eq!(answer, Ok(expected));
}

#[test]
fn only_done_and_busy_are_good() {
    for status in 0..=255u8 {
        let answer = format!("00 {status:02x} ff 00 00 00 02 00 81 01 03");
        let expected = match status {
            0x01 | 0x02 => Ok(Reading::Firmware("1.3".into())),
            0x03 => Err(Wrong::Failed),
            0x04 => Err(Wrong::TimedOut),
            0x05 => Err(Wrong::NotSupported),
            other => Err(Wrong::Status(other)),
        };
        assert_eq!(keyboard(Question::Firmware, &answer), expected);
    }
}

#[test]
fn an_answer_to_another_question_is_wrong() {
    for answer in [
        "00 02 ff 00 00 00 02 00 84 01 03",
        "00 02 ff 00 00 00 02 0f 81 01 03",
        "00 02 ff 01 00 00 02 00 81 01 03",
        "00 02 ff 00 01 00 02 00 81 01 03",
        "00 03 ff 00 00 00 02 00 84 01 03",
    ] {
        let answer = keyboard(Question::Firmware, answer);
        assert_eq!(answer, Err(Wrong::AnotherQuestion));
    }
}

#[test]
fn an_answer_of_another_length_is_wrong() {
    let sent = asked(QuestionList::BlackWidowV4, Question::Firmware);
    let good = with_checksum("00 02 ff 00 00 00 02 00 81 01 03");
    let good = good.bytes();
    for answer in [&good[..90], &good[..0], &[good, &[0]].concat()] {
        assert_eq!(read(Question::Firmware, &sent, answer), Err(Wrong::Length));
    }
}

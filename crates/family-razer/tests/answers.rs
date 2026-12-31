// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(
    clippy::expect_used,
    clippy::indexing_slicing,
    clippy::wildcard_enum_match_arm
)]

mod common;

use common::with_checksum;
use family_razer::packet::questions;
use family_razer::{Light, Question, QuestionList, Reading, Wrong, read, taken};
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
fn only_done_is_good() {
    for status in 0..=255u8 {
        let answer = format!("00 {status:02x} ff 00 00 00 02 00 81 01 03");
        let expected = match status {
            0x01 => Err(Wrong::Busy),
            0x02 => Ok(Reading::Firmware("1.3".into())),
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
        "00 02 1f 00 00 00 02 00 81 01 03",
        "00 01 1f 00 00 00 02 00 81 01 03",
        "00 02 ff 01 00 00 02 00 81 01 03",
        "00 02 ff 00 01 00 02 00 81 01 03",
        "00 03 ff 00 00 00 02 00 84 01 03",
        "01 02 ff 00 00 00 02 00 81 01 03",
        "00 02 ff 00 00 01 02 00 81 01 03",
    ] {
        let answer = keyboard(Question::Firmware, answer);
        assert_eq!(answer, Err(Wrong::AnotherQuestion));
    }
}

#[test]
fn a_firmware_needs_both_its_bytes_in_the_size_of_the_answer() {
    for size in (0..=255u8).filter(|&size| size != 2) {
        let answer = format!("00 02 ff 00 00 00 {size:02x} 00 81 01 03");
        let answer = keyboard(Question::Firmware, &answer);
        assert_eq!(answer, Err(Wrong::Size), "{size}");
    }
}

#[test]
fn two_questions_of_the_keyboard_have_an_answer_of_another_size() {
    for (list, name) in [
        (QuestionList::BasiliskV3, "mouse"),
        (QuestionList::BlackWidowV4, "keyboard"),
    ] {
        for (question, sent) in questions(list) {
            let asked = sent.bytes()[6];
            let good: Vec<u8> = (0..=255)
                .filter(|&size| {
                    let mut answer = sent.bytes().to_vec();
                    (answer[1], answer[6]) = (2, size);
                    answer[89] ^= asked ^ size;
                    read(question, &sent, &answer) != Err(Wrong::Size)
                })
                .collect();
            let expected = match question {
                Question::Mode => vec![1, 2],
                Question::FinePollingRate => vec![1, 2],
                _ => vec![asked],
            };
            assert_eq!(good, expected, "{name} {question:?}");
        }
    }
}

#[test]
fn an_answer_about_another_light_is_wrong() {
    for (light, answer) in [
        (Light::Logo, "00 02 1f 00 00 00 03 0f 84 01 01 ff"),
        (Light::Wheel, "00 03 1f 00 00 00 03 0f 84 01 00 00"),
        (Light::Wheel, "00 02 1f 00 00 00 03 0f 84 00 01 ff"),
    ] {
        let answer = mouse(Question::Brightness(light), answer);
        assert_eq!(answer, Err(Wrong::AnotherQuestion));
    }
}

#[test]
fn an_answer_with_one_wrong_bit_is_wrong() {
    let sent = asked(QuestionList::BlackWidowV4, Question::Firmware);
    let good = with_checksum("00 02 ff 00 00 00 02 00 81 01 03");
    for at in 3..90 {
        let mut answer = good.bytes().to_vec();
        answer[at] ^= 0x10;
        let read = read(Question::Firmware, &sent, &answer);
        assert_eq!(read, Err(Wrong::Checksum), "{at}");
    }
}

#[test]
fn an_answer_to_a_color_is_checked_the_same_way() {
    let sent = with_checksum("00 00 1f 00 00 00 0c 0f 02 00 00 08");
    let answered = |answer: &str| taken(&sent, with_checksum(answer).bytes());
    assert_eq!(answered("00 02 1f 00 00 00 0c 0f 02 00 00 08"), Ok(()));
    assert_eq!(answered("00 01 1f 00 00 00 0c 0f 02"), Err(Wrong::Busy));
    assert_eq!(answered("00 03 1f 00 00 00 0c 0f 02"), Err(Wrong::Failed));
    let other = answered("00 02 1f 00 00 00 26 0f 03");
    assert_eq!(other, Err(Wrong::AnotherQuestion));
}

#[test]
fn each_question_names_the_no_that_may_be_passed_over() {
    let every = [QuestionList::BasiliskV3, QuestionList::BlackWidowV4];
    for (question, _) in every.into_iter().flat_map(questions) {
        let passed: Vec<Wrong> = [
            Wrong::Length,
            Wrong::Size,
            Wrong::Checksum,
            Wrong::AnotherQuestion,
            Wrong::Busy,
            Wrong::Failed,
            Wrong::TimedOut,
            Wrong::NotSupported,
            Wrong::Status(0),
        ]
        .into_iter()
        .filter(|&no| question.may_end_in(no))
        .collect();
        let expected = match question {
            Question::Firmware => vec![],
            Question::Brightness(_) => vec![Wrong::Failed, Wrong::NotSupported],
            _ => vec![Wrong::NotSupported],
        };
        assert_eq!(passed, expected, "{question:?}");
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

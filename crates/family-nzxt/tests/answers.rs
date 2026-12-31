// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

use family::Brand;
use family_nzxt::{Nzxt, Question, Reading, Variant, Wrong, packet, read};
use sim::nzxt::{CHIP_NUMBER, FAN, NOTHING, fan_report, reply};

const DUO: [u8; 6] = [0x15, 0, 0, 0, 0, 0];
const CONNECTED: Question = Question::Connected { channels: 3 };

fn bytes(start: &str) -> Vec<u8> {
    let filled = start.replace(
        "xx xx xx xx xx xx xx xx xx xx xx xx",
        "4d 41 44 45 2d 55 50 2d 43 48 49 50",
    );
    let pairs = filled.split(' ');
    let mut bytes: Vec<u8> = pairs
        .map(|pair| u8::from_str_radix(pair, 16).expect("hex"))
        .collect();
    assert_eq!(bytes[2..14], *CHIP_NUMBER);
    bytes.resize(64, 0);
    bytes
}

fn asked(question: Question) -> Vec<u8> {
    let all = packet::questions(Variant { channels: 3 }).into_iter();
    let mut found = all.filter(|(one, _)| *one == question);
    found.next().expect("a question").1.bytes().to_vec()
}

#[test]
fn the_answers_of_both_reports_are_read() {
    for (question, answer, reading) in [
        (
            Question::Firmware,
            "11 01 xx xx xx xx xx xx xx xx xx xx xx xx 12 20 01 01 05",
            Reading::Firmware("1.5.0".into()),
        ),
        (
            Question::Firmware,
            "11 01 xx xx xx xx xx xx xx xx xx xx xx xx 1f 20 01 01 07",
            Reading::Firmware("1.7.0".into()),
        ),
        (
            CONNECTED,
            "21 03 xx xx xx xx xx xx xx xx xx xx xx xx 03 17 00 00 00 00 00 17 00 00 00 00 00 17",
            Reading::Connected(vec![FAN, FAN, FAN]),
        ),
        (
            Question::Connected { channels: 6 },
            "21 03 xx xx xx xx xx xx xx xx xx xx xx xx 06 15 00 00 00 00 00 15 00 00 00 00 00 15",
            Reading::Connected(vec![DUO, DUO, DUO, NOTHING, NOTHING, NOTHING]),
        ),
    ] {
        assert_eq!(read(question, &bytes(answer)), Ok(reading), "{answer}");
    }
}

#[test]
fn an_accessory_nobody_knows_is_read_as_it_is() {
    let strange = [0, 0, 0xff, 0, 0x30, 0];
    let answer = reply(&asked(CONNECTED), [1, 5, 0], &[strange, NOTHING, FAN]);
    let reading = read(CONNECTED, &answer.expect("an answer"));
    assert_eq!(reading, Ok(Reading::Connected(vec![strange, NOTHING, FAN])));
}

#[test]
fn another_report_is_no_answer_yet() {
    let answer = |question| reply(&asked(question), [1, 5, 0], &[FAN; 3]).expect("an answer");
    let mut other_kind = answer(CONNECTED);
    other_kind[1] = 0x02;
    for (question, heard) in [
        (Question::Firmware, fan_report()),
        (CONNECTED, fan_report()),
        (Question::Firmware, answer(CONNECTED)),
        (CONNECTED, answer(Question::Firmware)),
        (CONNECTED, other_kind),
        (CONNECTED, Vec::new()),
        (Question::Firmware, vec![0x11]),
    ] {
        assert_eq!(
            read(question, &heard),
            Err(Wrong::AnotherReport),
            "{heard:02x?}"
        );
    }
    assert!(Nzxt::is_no_answer_yet(Wrong::AnotherReport));
}

#[test]
fn a_short_or_long_answer_is_refused() {
    for question in [Question::Firmware, CONNECTED] {
        let whole = reply(&asked(question), [1, 5, 0], &[FAN; 3]).expect("an answer");
        for length in (2..64).chain([65]) {
            let mut cut = whole.clone();
            cut.resize(length, 0);
            assert_eq!(read(question, &cut), Err(Wrong::Length), "{length}");
        }
    }
    assert!(!Nzxt::is_no_answer_yet(Wrong::Length));
}

#[test]
fn another_number_of_channels_than_the_model_has_is_refused() {
    let answer = reply(&asked(CONNECTED), [1, 5, 0], &[FAN; 3]).expect("an answer");
    for channels in (0..=255).filter(|&channels| channels != 3) {
        let mut other = answer.clone();
        other[14] = channels;
        assert_eq!(read(CONNECTED, &other), Err(Wrong::Channels(channels)));
    }
    assert!(!Nzxt::is_no_answer_yet(Wrong::Channels(4)));
}

// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::packet::questions;
use family_razer::{Question, QuestionList, Reading, Wrong, read, taken};
use hid::{Kind, Packet};

use super::{Exchange, of_the_maker};

const LISTS: [QuestionList; 2] = [QuestionList::BasiliskV3, QuestionList::BlackWidowV4];
const SIZE_AT: usize = 6;
const ABOUT: [usize; 2] = [0, 2];
const CHECKED: std::ops::RangeInclusive<usize> = 3..=89;
const NINETY_BYTES_TO_SET: [u8; 5] = [0x75, 0x08, 0x95, 0x5a, 0xb1];

fn ours(asked: &Packet) -> Option<Question> {
    let mut all = LISTS.into_iter().flat_map(questions);
    let found = all.find(|(_, packet)| packet == asked);
    found.map(|(question, _)| question)
}

fn heard(asked: &Packet, got: &[u8]) -> Result<Option<Reading>, Wrong> {
    match ours(asked) {
        Some(question) => read(question, asked, got).map(Some),
        None => taken(asked, got).map(|()| None),
    }
}

fn means(asked: &Packet, got: &[u8]) -> String {
    let start = match ours(asked) {
        Some(_) => "refused",
        None => "not asked by us",
    };
    match heard(asked, got) {
        Ok(Some(reading)) => in_words(&reading),
        Ok(None) => format!("{start}, done"),
        Err(wrong) => format!("{start}, {}", no_in_words(wrong, got)),
    }
}

fn in_words(reading: &Reading) -> String {
    match reading {
        Reading::Firmware(firmware) => format!("firmware {firmware}"),
        Reading::Mode(a, b) => format!("mode {a} {b}"),
        Reading::Layout(layout) => format!("layout {layout}"),
        Reading::PollingRate {
            hertz: Some(hertz), ..
        } => format!("polling rate {hertz}"),
        Reading::PollingRate { code, hertz: None } => {
            format!("polling rate with unknown code {code:02x}")
        }
        Reading::Dpi { x, y } => format!("DPI {x} {y}"),
        Reading::DpiSteps { active, count } => format!("DPI step {active} of {count}"),
        Reading::Brightness(brightness) => format!("brightness {brightness}"),
    }
}

fn no_in_words(wrong: Wrong, got: &[u8]) -> String {
    match wrong {
        Wrong::Length => format!("length {}", got.len()),
        Wrong::Size => format!("size {}", got[SIZE_AT]),
        Wrong::Checksum => "wrong checksum".into(),
        Wrong::AnotherQuestion => "answer to another question".into(),
        Wrong::Busy => "busy".into(),
        Wrong::Failed => "failed".into(),
        Wrong::TimedOut => "timed out".into(),
        Wrong::NotSupported => "not supported".into(),
        Wrong::Status(status) => format!("status {status:02x}"),
    }
}

fn packet(exchange: &Exchange) -> Packet {
    Packet::new(Kind::Feature, exchange.asked.clone())
}

#[test]
fn every_recorded_answer_means_what_its_file_says() {
    let recordings = of_the_maker("razer");
    assert!(!recordings.is_empty());
    let mut wrong = Vec::new();
    for recording in &recordings {
        for one in &recording.exchanges {
            let means = means(&packet(one), &one.got);
            if means != one.means {
                wrong.push(format!("{}, line {}: {means}", recording.path, one.line));
            }
        }
    }
    assert_eq!(wrong, Vec::<String>::new());
}

#[test]
fn a_recorded_answer_with_one_changed_bit_is_refused() {
    for recording in of_the_maker("razer") {
        for one in &recording.exchanges {
            let asked = packet(one);
            for (at, bit) in ABOUT.into_iter().chain(CHECKED).flat_map(each_bit) {
                let mut got = one.got.clone();
                got[at] ^= bit;
                let why = if at < *CHECKED.start() {
                    Wrong::AnotherQuestion
                } else {
                    Wrong::Checksum
                };
                assert_eq!(heard(&asked, &got), Err(why), "{} {at}", recording.path);
            }
        }
    }
}

fn each_bit(at: usize) -> impl Iterator<Item = (usize, u8)> {
    (0..8).map(move |bit| (at, 1 << bit))
}

#[test]
fn a_recorded_descriptor_has_room_for_our_packets() {
    let mut seen = 0;
    for recording in of_the_maker("razer") {
        for descriptor in &recording.descriptors {
            let mut parts = descriptor.windows(NINETY_BYTES_TO_SET.len());
            assert!(parts.any(|part| part == NINETY_BYTES_TO_SET));
            seen += 1;
        }
    }
    assert!(seen > 0);
}

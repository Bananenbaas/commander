// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::Range;
use std::time::Duration;

use family::{Allowed, Answered, Brand, Group, Key, Parts};
use hid::{Pace, Packet};
use model::{Description, Family};

use crate::variant::MOST_CHANNELS;
use crate::{NzxtGate, Question, Reading, Variant, Wrong, answer, may_change, models, packet};

#[derive(Clone, Debug)]
pub struct Nzxt;

impl Family for Nzxt {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = 0x1e71;
    const ZONES: &'static [&'static str] = &[
        "channel-1",
        "channel-2",
        "channel-3",
        "channel-4",
        "channel-5",
        "channel-6",
    ];
    const SOFTWARE: &'static [&'static str] = &["nzxt-cam"];

    fn only_reads(group: Group) -> bool {
        group.only_reads()
    }

    fn is_stored(group: Group) -> bool {
        group.is_stored()
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (variant.channels, packet::LEDS)
    }

    fn mistake_in(variant: Variant) -> Option<&'static str> {
        let good = (1..=MOST_CHANNELS).contains(&variant.channels);
        (!good).then_some("expected `channels` to be a number from 1 to 6")
    }
}

impl Brand for Nzxt {
    type Question = Question;
    type Reading = Reading;
    type Wrong = Wrong;

    const NAME: &'static str = "nzxt";
    const PACE: Pace = Pace {
        pause: Duration::from_millis(130),
        within: Duration::from_secs(1),
    };
    const PATIENCE: Duration = Duration::from_millis(1500);
    const SILENCE: Duration = Duration::from_secs(6);
    const PRIVATE: Range<usize> = 2..14;
    const NO_FIRMWARE: Wrong = Wrong::AnotherReport;
    const FILES: &'static [(&'static str, &'static str)] = models::FILES;
    const MAY_BE_SENT_COLORS: &'static [Allowed] = may_change::MAY_BE_SENT_COLORS;

    fn gate(_: Key, variant: Variant) -> NzxtGate {
        NzxtGate::new(variant.channels)
    }

    fn questions(variant: Variant) -> Vec<(Question, Packet)> {
        packet::questions(variant)
    }

    fn is_needed(question: Question) -> bool {
        match question {
            Question::Firmware | Question::Connected { .. } => true,
        }
    }

    fn read(question: Question, _: &Packet, answer: &[u8]) -> Result<Reading, Wrong> {
        answer::read(question, answer)
    }

    fn is_no_answer_yet(no: Wrong) -> bool {
        no == Wrong::AnotherReport
    }

    fn firmware(reading: &Reading) -> Option<&str> {
        match reading {
            Reading::Firmware(firmware) => Some(firmware),
            Reading::Connected(_) => None,
        }
    }

    fn connected(model: &Description<Self>, answers: &[Answered<Self>]) -> Option<Vec<String>> {
        let channels = answers.iter().find_map(|(_, reading)| match reading {
            Ok(Reading::Connected(channels)) => Some(channels),
            Ok(Reading::Firmware(_)) | Err(_) => None,
        })?;
        let has_something = |row: u8| {
            let codes = channels.get(usize::from(row));
            codes.is_some_and(|codes| codes.iter().any(|&code| code != 0))
        };
        let zones = model.zones.iter().filter(|zone| has_something(zone.rows.0));
        Some(zones.map(|zone| zone.id.clone()).collect())
    }

    fn paint(_: &Description<Self>, parts: Parts) -> Vec<Packet> {
        packet::paint(parts)
    }
}

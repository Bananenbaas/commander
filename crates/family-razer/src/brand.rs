// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Duration;

use family::{Allowed, Brand, Key, Parts};
use hid::{Pace, Packet};
use model::Description;

use crate::{
    Frame, Group, Question, QuestionList, RazerGate, Reading, Variant, Wrong, answer, may_change,
    models, packet,
};

const NOT_TOGETHER: &str = "`questions` and `frame` don't belong together. The questions \
     `basilisk-v3` go with the frame `1-row-of-11`, and `blackwidow-v4` with `8-rows-of-23`";

#[derive(Clone, Debug)]
pub struct Razer;

impl model::Family for Razer {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = 0x1532;
    const ZONES: &'static [&'static str] = &["keys", "logo", "strip", "wheel"];
    const SOFTWARE: &'static [&'static str] = &["razer-synapse"];

    fn only_reads(group: Group) -> bool {
        group.only_reads()
    }

    fn is_stored(group: Group) -> bool {
        group.is_stored()
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (variant.frame.rows(), variant.frame.columns())
    }

    fn mistake_in(variant: Variant) -> Option<&'static str> {
        match (variant.questions, variant.frame) {
            (QuestionList::BasiliskV3, Frame::OneRowOf11)
            | (QuestionList::BlackWidowV4, Frame::EightRowsOf23) => None,
            (QuestionList::BasiliskV3, Frame::EightRowsOf23)
            | (QuestionList::BlackWidowV4, Frame::OneRowOf11) => Some(NOT_TOGETHER),
        }
    }
}

impl Brand for Razer {
    type Question = Question;
    type Reading = Reading;
    type Wrong = Wrong;

    const NAME: &'static str = "razer";
    const PACE: Pace = Pace {
        pause: packet::WAIT,
        within: Duration::from_secs(1),
    };
    const PATIENCE: Duration = Duration::from_millis(100);
    const NO_FIRMWARE: Wrong = Wrong::AnotherQuestion;
    const FILES: &'static [(&'static str, &'static str)] = models::FILES;
    const MAY_BE_SENT_COLORS: &'static [Allowed] = may_change::MAY_BE_SENT_COLORS;

    fn gate(_: Key, variant: Variant) -> RazerGate {
        RazerGate::new(variant)
    }

    fn questions(variant: Variant) -> Vec<(Question, Packet)> {
        packet::questions(variant.questions)
    }

    fn read(question: Question, sent: &Packet, answer: &[u8]) -> Result<Reading, Wrong> {
        answer::read(question, sent, answer)
    }

    fn firmware(reading: &Reading) -> Option<&str> {
        match reading {
            Reading::Firmware(firmware) => Some(firmware),
            Reading::Mode(..)
            | Reading::Layout(_)
            | Reading::PollingRate { .. }
            | Reading::Dpi { .. }
            | Reading::DpiSteps { .. }
            | Reading::Brightness(_) => None,
        }
    }

    fn paint(model: &Description<Self>, parts: Parts) -> Vec<Packet> {
        packet::paint(model.variant.frame, parts)
    }

    fn may_end_in(question: Question, no: Wrong) -> bool {
        question.may_end_in(no)
    }

    fn is_busy(no: Wrong) -> bool {
        no == Wrong::Busy
    }

    fn busy_is_taken() -> bool {
        true
    }

    fn is_no_answer_yet(no: Wrong) -> bool {
        no.is_no_answer_yet()
    }

    fn answers_after_a_color(variant: Variant) -> bool {
        variant.answer_after_color
    }

    fn taken(sent: &Packet, answer: &[u8]) -> Result<(), Wrong> {
        answer::taken(sent, answer)
    }
}

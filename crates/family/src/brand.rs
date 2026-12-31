// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt::Debug;
use std::ops::Range;
use std::time::Duration;

use hid::{Gate, Guarded, Pace, Packet};
use model::{Description, Family};
use serde::Deserialize;
use serde::de::DeserializeOwned;

use crate::{Allowed, Answered, Firmware, Parts};

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Group {
    Information,
    ColorFrame,
}

impl Group {
    pub fn only_reads(self) -> bool {
        match self {
            Self::Information => true,
            Self::ColorFrame => false,
        }
    }

    pub fn is_stored(self) -> bool {
        match self {
            Self::Information | Self::ColorFrame => false,
        }
    }
}

pub struct Key(());

impl Key {
    pub(crate) fn new() -> Self {
        Self(())
    }
}

pub trait Brand:
    Family<Group = Group, Variant: DeserializeOwned + Send + Sync>
    + Guarded<Gate: Gate<Family = Self, Firmware = Firmware> + Send>
    + Send
    + Sync
    + 'static
{
    type Question: Copy + Debug + Eq + Send + Sync;
    type Reading: Clone + Debug + Eq + Send + Sync;
    type Wrong: Copy + Debug + Eq + Send + Sync;

    const NAME: &'static str;
    const PACE: Pace;
    const PATIENCE: Duration;
    const SILENCE: Duration = Duration::from_secs(1);
    const NO_FIRMWARE: Self::Wrong;
    const FILES: &'static [(&'static str, &'static str)];
    const MAY_BE_SENT_COLORS: &'static [Allowed];

    fn gate(key: Key, variant: Self::Variant) -> Self::Gate;

    fn questions(variant: Self::Variant) -> Vec<(Self::Question, Packet)>;

    fn read(
        question: Self::Question,
        sent: &Packet,
        answer: &[u8],
    ) -> Result<Self::Reading, Self::Wrong>;

    fn firmware(reading: &Self::Reading) -> Option<&str>;

    fn private(_answer: &[u8]) -> Range<usize> {
        0..0
    }

    fn is_needed(_question: Self::Question) -> bool {
        false
    }

    fn connected(_model: &Description<Self>, _answers: &[Answered<Self>]) -> Option<Vec<String>> {
        None
    }

    fn paint(model: &Description<Self>, parts: Parts) -> Vec<Packet>;

    fn may_end_in(_question: Self::Question, _no: Self::Wrong) -> bool {
        false
    }

    fn is_busy(_no: Self::Wrong) -> bool {
        false
    }

    fn busy_is_taken() -> bool {
        false
    }

    fn is_no_answer_yet(_no: Self::Wrong) -> bool {
        false
    }

    fn answers_after_a_color(_variant: Self::Variant) -> bool {
        false
    }

    fn taken(_sent: &Packet, _answer: &[u8]) -> Result<(), Self::Wrong> {
        Ok(())
    }
}

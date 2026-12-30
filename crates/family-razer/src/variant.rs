// SPDX-License-Identifier: GPL-2.0-or-later

use model::word;
use serde::Deserialize;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Light {
    Strip,
    Wheel,
    Logo,
    Keys,
}

impl Light {
    pub fn number(self) -> u8 {
        match self {
            Self::Strip => 0x00,
            Self::Wheel => 0x01,
            Self::Logo => 0x04,
            Self::Keys => 0x05,
        }
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Question {
    Firmware,
    Mode,
    Layout,
    PollingRate,
    FinePollingRate,
    Dpi,
    DpiSteps,
    Brightness(Light),
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
pub enum QuestionList {
    #[serde(rename = "basilisk-v3")]
    BasiliskV3,
    #[serde(rename = "blackwidow-v4")]
    BlackWidowV4,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
pub enum Frame {
    #[serde(rename = "1-row-of-11")]
    OneRowOf11,
    #[serde(rename = "8-rows-of-23")]
    EightRowsOf23,
}

impl Frame {
    pub fn rows(self) -> u8 {
        match self {
            Self::OneRowOf11 => 1,
            Self::EightRowsOf23 => 8,
        }
    }

    pub fn columns(self) -> u8 {
        match self {
            Self::OneRowOf11 => 11,
            Self::EightRowsOf23 => 23,
        }
    }
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Variant {
    #[serde(deserialize_with = "word")]
    pub questions: QuestionList,
    #[serde(deserialize_with = "word")]
    pub frame: Frame,
    pub answer_after_color: bool,
}

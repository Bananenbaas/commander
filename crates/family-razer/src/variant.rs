// SPDX-License-Identifier: GPL-2.0-or-later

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

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum QuestionList {
    BasiliskV3,
    BlackWidowV4,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Frame {
    OneRowOf11,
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

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Variant {
    pub questions: QuestionList,
    pub frame: Frame,
    pub answer_after_color: bool,
}

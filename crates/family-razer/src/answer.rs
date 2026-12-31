// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Packet;

use crate::Question;

const SIZE_AT: usize = 6;
const NOTHING_YET: u8 = 0x00;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Reading {
    Firmware(String),
    Mode(u8, u8),
    Layout(u8),
    PollingRate { code: u8, hertz: Option<u16> },
    Dpi { x: u16, y: u16 },
    DpiSteps { active: u8, count: u8 },
    Brightness(u8),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Wrong {
    Length,
    Size,
    Checksum,
    AnotherQuestion,
    Busy,
    Failed,
    TimedOut,
    NotSupported,
    Status(u8),
}

impl Wrong {
    pub(crate) fn is_no_answer_yet(self) -> bool {
        matches!(
            self,
            Self::Busy | Self::AnotherQuestion | Self::Status(NOTHING_YET)
        )
    }
}

impl Question {
    pub fn may_end_in(self, no: Wrong) -> bool {
        match self {
            Self::Firmware => false,
            Self::Mode
            | Self::Layout
            | Self::PollingRate
            | Self::FinePollingRate
            | Self::Dpi
            | Self::DpiSteps => no == Wrong::NotSupported,
            Self::Brightness(_) => no == Wrong::NotSupported || no == Wrong::Failed,
        }
    }

    fn has_an_answer_of(self, size: u8, asked: Option<&u8>) -> bool {
        match self {
            Self::Mode => size == 0x01 || asked == Some(&size),
            Self::FinePollingRate => matches!(size, 0x01 | 0x02),
            Self::Firmware
            | Self::Layout
            | Self::PollingRate
            | Self::Dpi
            | Self::DpiSteps
            | Self::Brightness(_) => asked == Some(&size),
        }
    }
}

struct Said<'a> {
    status: u8,
    size: u8,
    arguments: &'a [u8; 80],
}

pub fn read(question: Question, sent: &Packet, answer: &[u8]) -> Result<Reading, Wrong> {
    let Said {
        status,
        size,
        arguments,
    } = belongs(sent, answer)?;
    if let Question::Brightness(light) = question {
        let [stored, number, ..] = *arguments;
        if (stored, number) != (0x01, light.number()) {
            return Err(Wrong::AnotherQuestion);
        }
    }
    done(status)?;
    if !question.has_an_answer_of(size, sent.bytes().get(SIZE_AT)) {
        return Err(Wrong::Size);
    }
    Ok(reading(question, arguments))
}

pub fn taken(sent: &Packet, answer: &[u8]) -> Result<(), Wrong> {
    done(belongs(sent, answer)?.status)
}

fn belongs<'a>(sent: &Packet, answer: &'a [u8]) -> Result<Said<'a>, Wrong> {
    let answer: &[u8; 91] = answer.try_into().map_err(|_| Wrong::Length)?;
    let [number, status, transaction, checked @ .., checksum, _] = answer;
    if checked.iter().fold(0, |sum, b| sum ^ b) != *checksum {
        return Err(Wrong::Checksum);
    }
    let [
        left_high,
        left_low,
        protocol,
        size,
        class,
        command,
        arguments @ ..,
    ] = checked;
    let about = [
        number,
        transaction,
        left_high,
        left_low,
        protocol,
        class,
        command,
    ];
    let asked = [0, 2, 3, 4, 5, 7, 8].map(|at| sent.bytes().get(at));
    if asked != about.map(Some) {
        return Err(Wrong::AnotherQuestion);
    }
    Ok(Said {
        status: *status,
        size: *size,
        arguments,
    })
}

fn done(status: u8) -> Result<(), Wrong> {
    match status {
        0x01 => Err(Wrong::Busy),
        0x02 => Ok(()),
        0x03 => Err(Wrong::Failed),
        0x04 => Err(Wrong::TimedOut),
        0x05 => Err(Wrong::NotSupported),
        other => Err(Wrong::Status(other)),
    }
}
fn reading(question: Question, arguments: &[u8; 80]) -> Reading {
    let [a, b, c, d, e, ..] = *arguments;
    match question {
        Question::Firmware => Reading::Firmware(format!("{a}.{b}")),
        Question::Mode => Reading::Mode(a, b),
        Question::Layout => Reading::Layout(a),
        Question::PollingRate => Reading::PollingRate {
            code: a,
            hertz: polling_rate(a),
        },
        Question::FinePollingRate => Reading::PollingRate {
            code: b,
            hertz: fine_polling_rate(b),
        },
        Question::Dpi => Reading::Dpi {
            x: u16::from_be_bytes([b, c]),
            y: u16::from_be_bytes([d, e]),
        },
        Question::DpiSteps => Reading::DpiSteps {
            active: b,
            count: c,
        },
        Question::Brightness(_) => Reading::Brightness(c),
    }
}

fn polling_rate(code: u8) -> Option<u16> {
    match code {
        0x01 => Some(1000),
        0x02 => Some(500),
        0x08 => Some(125),
        _ => None,
    }
}

fn fine_polling_rate(code: u8) -> Option<u16> {
    match code {
        0x01 => Some(8000),
        0x02 => Some(4000),
        0x04 => Some(2000),
        0x08 => Some(1000),
        0x10 => Some(500),
        0x20 => Some(250),
        0x40 => Some(125),
        _ => None,
    }
}

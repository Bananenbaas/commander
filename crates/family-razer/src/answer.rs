// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Packet;

use crate::Question;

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
    Checksum,
    AnotherQuestion,
    Busy,
    Failed,
    TimedOut,
    NotSupported,
    Status(u8),
}

impl Wrong {
    pub fn is_a_no(self) -> bool {
        match self {
            Self::Failed | Self::TimedOut | Self::NotSupported => true,
            Self::Length
            | Self::Checksum
            | Self::AnotherQuestion
            | Self::Busy
            | Self::Status(_) => false,
        }
    }
}

pub fn read(question: Question, sent: &Packet, answer: &[u8]) -> Result<Reading, Wrong> {
    let (status, arguments) = belongs(sent, answer)?;
    if let Question::Brightness(light) = question {
        let [stored, number, ..] = *arguments;
        if (stored, number) != (0x01, light.number()) {
            return Err(Wrong::AnotherQuestion);
        }
    }
    done(status)?;
    Ok(reading(question, arguments))
}

pub fn taken(sent: &Packet, answer: &[u8]) -> Result<(), Wrong> {
    done(belongs(sent, answer)?.0)
}

fn belongs<'a>(sent: &Packet, answer: &'a [u8]) -> Result<(u8, &'a [u8; 80]), Wrong> {
    let answer: &[u8; 91] = answer.try_into().map_err(|_| Wrong::Length)?;
    let [_, status, transaction, checked @ .., checksum, _] = answer;
    if checked.iter().fold(0, |sum, b| sum ^ b) != *checksum {
        return Err(Wrong::Checksum);
    }
    let [left_high, left_low, _, _, class, command, arguments @ ..] = checked;
    let about = [transaction, left_high, left_low, class, command];
    let asked = [2, 3, 4, 7, 8].map(|at| sent.bytes().get(at));
    if asked != about.map(Some) {
        return Err(Wrong::AnotherQuestion);
    }
    Ok((*status, arguments))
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

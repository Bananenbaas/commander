// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Duration;

use hid::{Kind, Packet};
use model::{Cell, Zone};

use crate::{Frame, Light, Question, QuestionList};

pub const WAIT: Duration = Duration::from_millis(10);

const CHECKSUM_AT: usize = 89;
const CHECKED_FROM: usize = 3;
const NEW: u8 = 0x1f;
const OLD: u8 = 0xff;

const DEVICE: u8 = 0x00;
const POINTER: u8 = 0x04;
const MATRIX: u8 = 0x0f;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Color {
    pub red: u8,
    pub green: u8,
    pub blue: u8,
}

impl Color {
    pub const OFF: Self = Self {
        red: 0,
        green: 0,
        blue: 0,
    };

    pub fn at(self, percent: u8) -> Self {
        let percent = u16::from(percent.min(100));
        let scale = |part: u8| ((u16::from(part) * percent + 50) / 100) as u8;
        Self {
            red: scale(self.red),
            green: scale(self.green),
            blue: scale(self.blue),
        }
    }
}

pub fn questions(list: QuestionList) -> Vec<(Question, Packet)> {
    let listed: &[(Question, u8)] = match list {
        QuestionList::BasiliskV3 => &[
            (Question::Firmware, NEW),
            (Question::Mode, NEW),
            (Question::PollingRate, NEW),
            (Question::Dpi, NEW),
            (Question::DpiSteps, OLD),
            (Question::Brightness(Light::Strip), NEW),
            (Question::Brightness(Light::Wheel), NEW),
            (Question::Brightness(Light::Logo), NEW),
        ],
        QuestionList::BlackWidowV4 => &[
            (Question::Firmware, OLD),
            (Question::Mode, OLD),
            (Question::Layout, OLD),
            (Question::FinePollingRate, NEW),
            (Question::Brightness(Light::Keys), NEW),
        ],
    };
    listed
        .iter()
        .map(|&(question, transaction)| (question, ask(question, transaction)))
        .collect()
}

fn ask(question: Question, transaction: u8) -> Packet {
    match question {
        Question::Firmware => report(transaction, 0x02, DEVICE, 0x81, &[]),
        Question::Mode => report(transaction, 0x02, DEVICE, 0x84, &[]),
        Question::Layout => report(transaction, 0x02, DEVICE, 0x86, &[]),
        Question::PollingRate => report(transaction, 0x01, DEVICE, 0x85, &[]),
        Question::FinePollingRate => report(transaction, 0x01, DEVICE, 0xc0, &[]),
        Question::Dpi => report(transaction, 0x07, POINTER, 0x85, &[]),
        Question::DpiSteps => report(transaction, 0x26, POINTER, 0x86, &[0x01]),
        Question::Brightness(light) => {
            report(transaction, 0x03, MATRIX, 0x84, &[0x01, light.number()])
        }
    }
}

pub fn paint(frame: Frame, parts: &[(&Zone, Color)]) -> Vec<Packet> {
    let show = report(NEW, 0x0c, MATRIX, 0x02, &[0x00, 0x00, 0x08]);
    (0..frame.rows())
        .map(|row| color_row(frame, row, parts))
        .chain([show])
        .collect()
}

fn color_row(frame: Frame, row: u8, parts: &[(&Zone, Color)]) -> Packet {
    let mut arguments = vec![0x00, 0x00, row, 0x00, frame.columns() - 1];
    for column in 0..frame.columns() {
        let color = color_of(Cell { row, column }, parts);
        arguments.extend([color.red, color.green, color.blue]);
    }
    let size = 5 + 3 * frame.columns();
    report(NEW, size, MATRIX, 0x03, &arguments)
}

fn color_of(cell: Cell, parts: &[(&Zone, Color)]) -> Color {
    parts
        .iter()
        .find(|(zone, _)| zone.holds(cell))
        .map_or(Color::OFF, |&(_, color)| color)
}

fn report(transaction: u8, size: u8, class: u8, command: u8, arguments: &[u8]) -> Packet {
    let mut bytes = vec![0, 0, transaction, 0, 0, 0, size, class, command];
    bytes.extend(arguments);
    bytes.resize(CHECKSUM_AT, 0);
    let checksum = bytes.iter().skip(CHECKED_FROM).fold(0, |sum, b| sum ^ b);
    bytes.extend([checksum, 0]);
    Packet::new(Kind::Feature, bytes)
}

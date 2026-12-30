// SPDX-License-Identifier: GPL-2.0-or-later

use hid::{Gate, Guarded, Need, Packet};
use model::Cell;

use crate::session::Firmware;
use crate::{Frame, Group, QuestionList, Razer, Variant};

const MOUSE_QUESTIONS: &[[u8; 6]] = &[
    [0x1f, 0x02, 0x00, 0x81, 0x00, 0x00],
    [0x1f, 0x02, 0x00, 0x84, 0x00, 0x00],
    [0x1f, 0x01, 0x00, 0x85, 0x00, 0x00],
    [0x1f, 0x07, 0x04, 0x85, 0x00, 0x00],
    [0xff, 0x26, 0x04, 0x86, 0x01, 0x00],
    [0x1f, 0x03, 0x0f, 0x84, 0x01, 0x00],
    [0x1f, 0x03, 0x0f, 0x84, 0x01, 0x01],
    [0x1f, 0x03, 0x0f, 0x84, 0x01, 0x04],
];

const KEYBOARD_QUESTIONS: &[[u8; 6]] = &[
    [0xff, 0x02, 0x00, 0x81, 0x00, 0x00],
    [0xff, 0x02, 0x00, 0x84, 0x00, 0x00],
    [0xff, 0x02, 0x00, 0x86, 0x00, 0x00],
    [0x1f, 0x01, 0x00, 0xc0, 0x00, 0x00],
    [0x1f, 0x03, 0x0f, 0x84, 0x01, 0x05],
];

#[derive(Debug)]
pub struct RazerGate {
    variant: Variant,
}

struct Report<'a> {
    transaction: u8,
    size: u8,
    command: (u8, u8),
    arguments: &'a [u8; 80],
}

impl RazerGate {
    pub(crate) fn new(variant: Variant) -> Self {
        Self { variant }
    }

    fn is_question(&self, report: &Report) -> bool {
        let listed = match self.variant.questions {
            QuestionList::BasiliskV3 => MOUSE_QUESTIONS,
            QuestionList::BlackWidowV4 => KEYBOARD_QUESTIONS,
        };
        let [first, second, rest @ ..] = report.arguments;
        let (class, command) = report.command;
        let asked = [
            report.transaction,
            report.size,
            class,
            command,
            *first,
            *second,
        ];
        listed.contains(&asked) && dark(rest)
    }

    fn lit(&self, report: &Report) -> Option<Vec<Cell>> {
        let (size, rows, last_column) = match self.variant.frame {
            Frame::OneRowOf11 => (0x26, 1, 0x0a),
            Frame::EightRowsOf23 => (0x4a, 8, 0x16),
        };
        let [0, 0, row, 0, last, colors @ ..] = report.arguments else {
            return None;
        };
        if report.transaction != 0x1f || report.size != size || *row >= rows || *last != last_column
        {
            return None;
        }
        let lit = (0u8..)
            .zip(colors.chunks(3))
            .filter(|(_, color)| !dark(color))
            .map(|(column, _)| Cell { row: *row, column });
        let lit: Vec<Cell> = lit.collect();
        lit.iter()
            .all(|cell| cell.column <= last_column)
            .then_some(lit)
    }
}

impl Gate for RazerGate {
    type Family = Razer;
    type Firmware = Firmware;

    fn look(&self, packet: &Packet) -> Option<Need<Group>> {
        let report = Report::of(packet)?;
        let color = |cells| Need {
            group: Group::ColorFrame,
            cells,
        };
        if report.command == (0x0f, 0x03) {
            self.lit(&report).map(color)
        } else if report.is_show() {
            Some(color(Vec::new()))
        } else {
            self.is_question(&report).then_some(Need {
                group: Group::Information,
                cells: Vec::new(),
            })
        }
    }
}

impl Guarded for Razer {
    type Gate = RazerGate;
}

impl<'a> Report<'a> {
    fn of(packet: &'a Packet) -> Option<Self> {
        let bytes: &[u8; 91] = packet.bytes().try_into().ok()?;
        let [
            0,
            0,
            transaction,
            0,
            0,
            0,
            size,
            class,
            command,
            arguments @ ..,
            checksum,
            0,
        ] = bytes
        else {
            return None;
        };
        let sum = arguments.iter().fold(size ^ class ^ command, |s, b| s ^ b);
        (sum == *checksum).then_some(Self {
            transaction: *transaction,
            size: *size,
            command: (*class, *command),
            arguments,
        })
    }

    fn is_show(&self) -> bool {
        let [0, 0, 8, rest @ ..] = self.arguments else {
            return false;
        };
        self.transaction == 0x1f && self.size == 0x0c && self.command == (0x0f, 0x02) && dark(rest)
    }
}

fn dark(bytes: &[u8]) -> bool {
    bytes.iter().all(|&b| b == 0)
}

// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::Range;

use family::{Firmware, Group};
use hid::{Gate, Guarded, Kind, Need, Packet};
use model::Cell;

use crate::Nzxt;

#[derive(Debug)]
pub struct NzxtGate {
    channels: u8,
}

impl NzxtGate {
    pub(crate) fn new(channels: u8) -> Self {
        Self { channels }
    }

    fn leds(&self, mask: u8, columns: Range<u8>) -> Option<Need<Group>> {
        let mut rows = (0..self.channels.min(6)).filter(|row| mask == 1 << row);
        let row = rows.next()?;
        Some(Need {
            group: Group::ColorFrame,
            cells: columns.map(|column| Cell { row, column }).collect(),
        })
    }
}

impl Gate for NzxtGate {
    type Family = Nzxt;
    type Firmware = Firmware;

    fn look(&self, packet: &Packet) -> Option<Need<Group>> {
        match packet.kind() {
            Kind::Output => {}
            Kind::Feature => return None,
        }
        let bytes: &[u8; 64] = packet.bytes().try_into().ok()?;
        match bytes {
            [0x10, 0x01, rest @ ..] | [0x20, 0x03, rest @ ..] if dark(rest) => Some(Need {
                group: Group::Information,
                cells: Vec::new(),
            }),
            [0x22, 0x10, mask, 0x00, _colors @ ..] => self.leds(*mask, 0..20),
            [0x22, 0x11, mask, 0x00, _colors @ ..] => self.leds(*mask, 20..40),
            [
                0x22,
                0xa0,
                mask,
                0x00,
                0x01,
                0x00,
                0x00,
                0x28,
                0x00,
                0x00,
                0x80,
                0x00,
                0x32,
                0x00,
                0x00,
                0x01,
                rest @ ..,
            ] if dark(rest) => self.leds(*mask, 0..40),
            _ => None,
        }
    }
}

impl Guarded for Nzxt {
    type Gate = NzxtGate;
}

fn dark(bytes: &[u8]) -> bool {
    bytes.iter().all(|&byte| byte == 0)
}

// SPDX-License-Identifier: GPL-2.0-or-later

use family::{Color, Parts};
use hid::{Kind, Packet};
use model::Cell;

use crate::{Question, Variant};

pub const LEDS: u8 = 40;

const LENGTH: usize = 64;
const HALVES: [(u8, std::ops::Range<u8>); 2] = [(0x10, 0..20), (0x11, 20..LEDS)];
const SHOW: [u8; 12] = [1, 0, 0, LEDS, 0, 0, 0x80, 0, 0x32, 0, 0, 1];

pub fn questions(variant: Variant) -> Vec<(Question, Packet)> {
    let channels = variant.channels;
    vec![
        (Question::Firmware, report(&[0x10, 0x01], &[])),
        (Question::Connected { channels }, report(&[0x20, 0x03], &[])),
    ]
}

pub fn paint(parts: Parts) -> Vec<Packet> {
    parts
        .iter()
        .flat_map(|part| channel(part.0, part.1))
        .collect()
}

fn channel(zone: &model::Zone, color: Color) -> Vec<Packet> {
    let (row, _) = zone.rows;
    let mask = 1 << row;
    let colors = HALVES.map(|(half, columns)| {
        let lit = |column| zone.holds(Cell { row, column });
        let colors = columns.map(|column| if lit(column) { color } else { Color::OFF });
        let bytes = colors.flat_map(|color| [color.green, color.red, color.blue]);
        report(&[0x22, half, mask, 0], &bytes.collect::<Vec<u8>>())
    });
    colors
        .into_iter()
        .chain([report(&[0x22, 0xa0, mask, 0], &SHOW)])
        .collect()
}

fn report(start: &[u8], rest: &[u8]) -> Packet {
    let mut bytes = [start, rest].concat();
    bytes.resize(LENGTH, 0);
    Packet::new(Kind::Output, bytes)
}

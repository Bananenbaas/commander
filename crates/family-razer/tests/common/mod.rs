// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::expect_used, clippy::indexing_slicing)]

pub mod talk;

use family_razer::Models;
use family_razer::packet::Color;
use hid::{Kind, Packet};
use sim::razer::TOYS;

const PRINTED: &str = include_str!("../../fixtures/packets.txt");

pub const BASILISK: &str = "1532:0099";
pub const BLACKWIDOW: &str = "1532:0287";

pub struct Line {
    pub device: &'static str,
    pub what: &'static str,
    pub name: &'static str,
    pub color: &'static str,
    pub wait: u64,
    pub answered: bool,
    pub packet: Packet,
}

pub fn printed(device: &str, what: &str) -> Vec<Line> {
    let lines = printed_for(device, what);
    assert!(!lines.is_empty(), "nothing printed for {device} {what}");
    lines
}

pub fn printed_for(device: &str, what: &str) -> Vec<Line> {
    PRINTED
        .lines()
        .filter(|line| !line.starts_with('#'))
        .map(parse)
        .filter(|line| line.device == device && line.what == what)
        .collect()
}

fn parse(line: &'static str) -> Line {
    let mut fields = line.split('|');
    let mut next = || fields.next().expect("a field");
    Line {
        device: next(),
        what: next(),
        name: next(),
        color: next(),
        wait: next().parse().expect("a number"),
        answered: next() == "yes",
        packet: Packet::new(Kind::Feature, bytes(next())),
    }
}

pub fn bytes(hex: &str) -> Vec<u8> {
    let digits: Vec<u8> = hex
        .chars()
        .filter(|c| !c.is_whitespace())
        .map(|c| c.to_digit(16).expect("a hex digit") as u8)
        .collect();
    digits
        .chunks(2)
        .map(|pair| pair[0] << 4 | pair[1])
        .collect()
}

pub fn with_checksum(start: &str) -> Packet {
    let mut packet = bytes(start);
    packet.resize(89, 0);
    let checksum = packet[3..].iter().fold(0, |sum, b| sum ^ b);
    packet.extend([checksum, 0]);
    Packet::new(Kind::Feature, packet)
}

pub fn toys() -> Models {
    Models::made_up(TOYS).expect("good toys")
}

pub fn color(name: &str) -> Color {
    let (red, green, blue) = match name {
        "red" => (255, 0, 0),
        "green" => (0, 255, 0),
        "blue" => (0, 0, 255),
        "off" => (0, 0, 0),
        other => panic!("no color {other}"),
    };
    Color { red, green, blue }
}

pub fn packets(lines: &[Line]) -> Vec<Packet> {
    lines.iter().map(|line| line.packet.clone()).collect()
}

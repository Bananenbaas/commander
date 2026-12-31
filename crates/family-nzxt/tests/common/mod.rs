// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::expect_used, clippy::indexing_slicing)]

use std::sync::{Arc, Mutex};

use family::{Color, Exchange, Look, May, Models, News, Session};
use family_nzxt::{Nzxt, Wrong};
use hid::{Kind, Packet, ReadOnly, ReadWrite, Stop};
use model::UsbId;
use sim::nzxt::TOYS;
use sim::{Computer, Pretend};

const PRINTED: &str = include_str!("../../fixtures/packets.txt");

pub const SMALL: &str = "1e71:2012";
pub const LARGE: &str = "1e71:201f";
pub const SHADES: [(&str, Look); 4] = [
    ("red", one(255, 0, 0)),
    ("green", one(0, 255, 0)),
    ("blue", one(0, 0, 255)),
    ("off", Look::Off),
];
pub const RED: Look = one(255, 0, 0);

pub type Told = Arc<Mutex<Vec<Exchange<Wrong>>>>;

pub const fn one(red: u8, green: u8, blue: u8) -> Look {
    Look::One {
        color: Color { red, green, blue },
        brightness: 100,
    }
}

pub fn report(start: &[u8]) -> Packet {
    let mut bytes = start.to_vec();
    bytes.resize(64, 0);
    Packet::new(Kind::Output, bytes)
}

pub fn printed(device: &str, what: &str, channel: &str, color: &str) -> Vec<Packet> {
    let packets: Vec<Packet> = PRINTED
        .lines()
        .filter(|line| !line.starts_with('#'))
        .map(|line| line.split('|').collect::<Vec<_>>())
        .filter(|line| line[0] == device && line[1] == what)
        .filter(|line| channel.is_empty() || line[2] == channel)
        .filter(|line| color.is_empty() || line[3] == color)
        .map(|line| report(&bytes(line[4])))
        .collect();
    assert!(!packets.is_empty(), "nothing printed for {device} {what}");
    packets
}

fn bytes(hex: &str) -> Vec<u8> {
    let pair = |at| u8::from_str_radix(&hex[at..at + 2], 16).expect("hex");
    (0..hex.len()).step_by(2).map(pair).collect()
}

pub fn toys() -> Models<Nzxt> {
    Models::made_up(TOYS).expect("good toys")
}

pub fn open(device: &Pretend, usb: UsbId) -> (Session<Nzxt, ReadOnly>, Told) {
    let devices = Computer::with(std::slice::from_ref(device));
    let lease = devices.lease(usb).expect("free");
    let told = Told::default();
    let into = told.clone();
    let tell = Arc::new(move |news| {
        if let News::Exchange(exchange) = news {
            into.lock().expect("a list").push(exchange);
        }
    });
    let session = Session::open(&toys(), &lease, &Stop::new(), tell);
    (session.expect("open"), told)
}

pub fn writing(device: &Pretend, usb: UsbId) -> Session<Nzxt, ReadWrite> {
    let (mut session, _) = open(device, usb);
    session.begin().expect("answers");
    match session.unlock() {
        May::Write(session) => session,
        May::Read(_) => panic!("still read only"),
    }
}

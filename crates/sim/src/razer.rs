// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Reports;
use model::{Collection, UsbId};

use crate::Pretend;

const NOTHING_YET: u8 = 0;
const BUSY: u8 = 1;
const DONE: u8 = 2;
const FAILED: u8 = 3;
const CHECKSUM_AT: usize = 89;
const SIZE_AT: usize = 6;

macro_rules! toys {
    ($($name:literal),*) => {
        &[$((
            concat!("crates/sim/toys/", $name, ".toml"),
            include_str!(concat!("../toys/", $name, ".toml")),
        )),*]
    };
}

pub const TOYS: &[(&str, &str)] = toys!["1532-ff01", "1532-ff02", "1532-ff03"];

pub fn listed_toys() -> Vec<(&'static str, String)> {
    let listed = |text: &str| {
        let text = text.replace("\"reported\"", "\"listed\"");
        text.replace(", \"color-frame\"", "")
    };
    let toys = TOYS.iter();
    toys.map(|(name, text)| (*name, listed(text))).collect()
}

pub const MOUSE: UsbId = toy(0xff01);
pub const KEYBOARD: UsbId = toy(0xff02);
pub const READ_ONLY_MOUSE: UsbId = toy(0xff03);

const fn toy(product: u16) -> UsbId {
    UsbId {
        vendor: 0x1532,
        product,
    }
}

pub fn keyboard(firmware: [u8; 2]) -> Pretend {
    pretend(KEYBOARD, 3, (0x01, 0x00), firmware)
}

pub fn mouse(firmware: [u8; 2]) -> Pretend {
    pretend(MOUSE, 3, (0x0c, 0x01), firmware)
}

pub fn read_only_mouse() -> Pretend {
    pretend(READ_ONLY_MOUSE, 3, (0x0c, 0x01), [1, 2])
}

pub fn with_collection(usb: UsbId, collection: &Collection, firmware: [u8; 2]) -> Option<Pretend> {
    let usage = *collection.usages.first()?;
    Some(pretend(usb, collection.interface?, usage, firmware))
}

fn pretend(usb: UsbId, interface: u8, usage: (u16, u16), firmware: [u8; 2]) -> Pretend {
    let reports = Reports {
        usage,
        feature: 91,
        ..Reports::default()
    };
    let device = Pretend::new(usb, interface, reports);
    device.answers(move |question| answered(question, firmware));
    device
}

pub fn answered(question: &[u8], firmware: [u8; 2]) -> Vec<u8> {
    let about = |at| question.get(at).copied().unwrap_or(0);
    let light = about(10);
    let sized = |size| {
        let mut other = question.to_vec();
        if let Some(at) = other.get_mut(SIZE_AT) {
            *at = size;
        }
        other
    };
    match (about(7), about(8)) {
        (0x00, 0x84) if about(2) == 0xff => answer(&sized(1), DONE, &[]),
        (0x00, 0xc0) => answer(&sized(2), DONE, &[0, 2]),
        (0x00, 0x81) => answer(question, DONE, &firmware),
        (0x00, 0x85) => answer(question, DONE, &[1]),
        (0x00, 0x86) => answer(question, DONE, &[1, 0x80]),
        (0x04, 0x85) => answer(question, DONE, &[0, 7, 8, 7, 8]),
        (0x04, 0x86) => answer(question, DONE, &[1, 2, 5]),
        (0x0f, 0x84) if light == 0 => answer(question, FAILED, &[1, 0, 0]),
        (0x0f, 0x84) => answer(question, DONE, &[1, light, 255]),
        _ => answer(
            question,
            DONE,
            question.get(9..CHECKSUM_AT).unwrap_or_default(),
        ),
    }
}

pub fn answer(question: &[u8], status: u8, arguments: &[u8]) -> Vec<u8> {
    let head = question.iter().take(9);
    let mut answer: Vec<u8> = head.chain(arguments).copied().collect();
    answer.resize(CHECKSUM_AT, 0);
    if let Some(at) = answer.get_mut(1) {
        *at = status;
    }
    let checksum = answer.iter().skip(3).fold(0, |sum, b| sum ^ b);
    answer.extend([checksum, 0]);
    answer
}

pub fn busy(question: &[u8]) -> Vec<u8> {
    with_status(question, BUSY)
}

pub fn nothing_yet(question: &[u8]) -> Vec<u8> {
    with_status(question, NOTHING_YET)
}

fn with_status(question: &[u8], status: u8) -> Vec<u8> {
    let mut packet = question.to_vec();
    if let Some(at) = packet.get_mut(1) {
        *at = status;
    }
    packet
}

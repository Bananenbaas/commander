// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Reports;
use model::UsbId;

use crate::Pretend;

const DONE: u8 = 2;
const FAILED: u8 = 3;
const CHECKSUM_AT: usize = 89;
const SIZE_AT: usize = 6;

pub const MOUSE: UsbId = UsbId {
    vendor: 0x1532,
    product: 0x0099,
};
pub const KEYBOARD: UsbId = UsbId {
    vendor: 0x1532,
    product: 0x0287,
};

pub fn mouse() -> Pretend {
    let mouse = pretend(MOUSE, (0x0c, 0x01));
    mouse.answers(|question| answered(question, [1, 2]));
    mouse
}

pub fn keyboard(firmware: [u8; 2]) -> Pretend {
    let keyboard = pretend(KEYBOARD, (0x01, 0x00));
    keyboard.answers(move |question| answered(question, firmware));
    keyboard
}

fn pretend(usb: UsbId, usage: (u16, u16)) -> Pretend {
    let reports = Reports {
        usage,
        feature: 91,
        ..Reports::default()
    };
    Pretend::new(usb, 3, reports)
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
        _ => answer(question, DONE, &[]),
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

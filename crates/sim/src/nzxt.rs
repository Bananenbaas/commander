// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Duration;

use hid::Reports;
use model::{Collection, UsbId};

use crate::Pretend;

const LENGTH: usize = 64;
const COUNT_AT: usize = 14;
const FIRST_CODE_AT: usize = 15;
const FIRMWARE_AT: usize = 17;

pub const CHIP_NUMBER: &[u8; 12] = b"MADE-UP-CHIP";
pub const NOTHING: [u8; 6] = [0; 6];
pub const FAN: [u8; 6] = [0x17, 0, 0, 0, 0, 0];

pub const TOYS: &[(&str, &str)] = &[
    (
        "crates/sim/toys/1e71-ff01.toml",
        include_str!("../toys/1e71-ff01.toml"),
    ),
    (
        "crates/sim/toys/1e71-ff02.toml",
        include_str!("../toys/1e71-ff02.toml"),
    ),
];

pub const SMALL: UsbId = toy(0xff01);
pub const LARGE: UsbId = toy(0xff02);

const fn toy(product: u16) -> UsbId {
    UsbId {
        vendor: 0x1e71,
        product,
    }
}

pub fn small(channels: [[u8; 6]; 3]) -> Pretend {
    controller(SMALL, [1, 5, 0], &channels)
}

pub fn large(channels: [[u8; 6]; 6]) -> Pretend {
    controller(LARGE, [1, 7, 0], &channels)
}

pub fn controller(usb: UsbId, firmware: [u8; 3], channels: &[[u8; 6]]) -> Pretend {
    let device = Pretend::new(
        usb,
        0,
        Reports {
            usage: (0xff00, 0x01),
            input: 64,
            output: 64,
            feature: 64,
            feature_numbers: vec![0x10, 0x20, 0x22, 0x60, 0x62],
        },
    );
    device.has_no_interface();
    has_now(&device, firmware, channels);
    device
}

pub fn with_collection(
    usb: UsbId,
    collection: &Collection,
    firmware: [u8; 3],
    channels: &[[u8; 6]],
) -> Option<Pretend> {
    let is_ours = collection.interface.is_none()
        && collection.usages.contains(&(0xff00, 0x01))
        && collection.feature == 64
        && collection.numbered;
    is_ours.then(|| controller(usb, firmware, channels))
}

pub fn has_now(device: &Pretend, firmware: [u8; 3], channels: &[[u8; 6]]) {
    let channels = channels.to_vec();
    device.replies(move |asked| reply(asked, firmware, &channels).into_iter().collect());
}

pub fn reply(asked: &[u8], firmware: [u8; 3], channels: &[[u8; 6]]) -> Option<Vec<u8>> {
    match asked {
        [0x10, 0x01, ..] => Some(report([0x11, 0x01], FIRMWARE_AT, &firmware)),
        [0x20, 0x03, ..] => {
            let count = u8::try_from(channels.len()).ok()?;
            let codes = [&[count], channels.concat().as_slice()].concat();
            Some(report([0x21, 0x03], COUNT_AT, &codes))
        }
        _ => None,
    }
}

pub fn fan_report() -> Vec<u8> {
    report([0x67, 0x02], FIRST_CODE_AT, &[0x02, 0x02, 0x02])
}

pub fn among_fan_reports(
    fans: &[u64],
    answer: Option<Vec<u8>>,
    after: u64,
) -> Vec<(Duration, Vec<u8>)> {
    let fans = fans.iter().map(|&after| (after, fan_report()));
    let all = fans.chain(answer.map(|answer| (after, answer)));
    all.map(|(after, one)| (Duration::from_millis(after), one))
        .collect()
}

fn report(start: [u8; 2], at: usize, values: &[u8]) -> Vec<u8> {
    let mut report = [&start[..], CHIP_NUMBER].concat();
    report.resize(at, 0);
    report.extend(values);
    report.resize(LENGTH, 0);
    report
}

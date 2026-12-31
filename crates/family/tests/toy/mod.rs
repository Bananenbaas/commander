// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::unwrap_used, clippy::indexing_slicing)]

use std::ops::Range;
use std::sync::{Arc, Mutex};
use std::time::Duration;

use family::{Allowed, Answered, Brand, Exchange, Firmware, Group, Key, Models, News, Parts};
use hid::{Gate, Guarded, Kind, Need, Pace, Packet, ReadOnly, Reports, Stop};
use model::{Cell, Description, Family, UsbId};
use serde::Deserialize;
use sim::{Computer, Pretend};

pub const TOY: UsbId = UsbId {
    vendor: 0x1532,
    product: 0xff01,
};
pub const FIRMWARE: u8 = 0x81;
pub const CONNECTED: u8 = 0x84;
pub const LIGHT: u8 = 0x03;
const NUMBERS: usize = 9;

#[derive(Clone, Debug)]
pub struct Hub;

#[derive(Debug)]
pub struct HubGate(());

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Variant {
    pub connectors: u8,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Question {
    Firmware,
    Connected,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Reading {
    Firmware(String),
    Connected(Vec<bool>),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Wrong {
    Other,
    NotYet,
}

pub fn packet(class: u8, command: u8, more: &[u8]) -> Packet {
    let mut bytes = vec![0, 0, 0, 0, 0, 0, 0, class, command];
    bytes.extend(more);
    bytes.resize(91, 0);
    Packet::new(Kind::Feature, bytes)
}

impl Family for Hub {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = TOY.vendor;
    const ZONES: &'static [&'static str] = &["one", "two", "three"];
    const SOFTWARE: &'static [&'static str] = &["razer-synapse"];

    fn only_reads(group: Group) -> bool {
        group.only_reads()
    }

    fn is_stored(group: Group) -> bool {
        group.is_stored()
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (variant.connectors, 1)
    }
}

impl Guarded for Hub {
    type Gate = HubGate;
}

impl Gate for HubGate {
    type Family = Hub;
    type Firmware = Firmware;

    fn look(&self, packet: &Packet) -> Option<Need<Group>> {
        let bytes = packet.bytes();
        let row = *bytes.get(NUMBERS + 2)?;
        Some(if bytes.get(8) == Some(&LIGHT) {
            Need {
                group: Group::ColorFrame,
                cells: vec![Cell { row, column: 0 }],
            }
        } else {
            Need {
                group: Group::Information,
                cells: Vec::new(),
            }
        })
    }
}

impl Brand for Hub {
    type Question = Question;
    type Reading = Reading;
    type Wrong = Wrong;

    const NAME: &'static str = "hub";
    const PACE: Pace = Pace {
        pause: Duration::ZERO,
        within: Duration::from_secs(5),
    };
    const PATIENCE: Duration = Duration::from_millis(40);
    const PRIVATE: Range<usize> = 2..6;
    const NO_FIRMWARE: Wrong = Wrong::Other;
    const FILES: &'static [(&'static str, &'static str)] = &[];
    const MAY_BE_SENT_COLORS: &'static [Allowed] = &[];

    fn gate(_: Key, _: Variant) -> HubGate {
        HubGate(())
    }

    fn questions(_: Variant) -> Vec<(Question, Packet)> {
        vec![
            (Question::Firmware, packet(0, FIRMWARE, &[])),
            (Question::Connected, packet(0, CONNECTED, &[])),
        ]
    }

    fn is_needed(question: Question) -> bool {
        question == Question::Connected
    }

    fn read(question: Question, _: &Packet, answer: &[u8]) -> Result<Reading, Wrong> {
        let numbers = &answer[NUMBERS..NUMBERS + 3];
        match (answer[1], question) {
            (2, Question::Firmware) => Ok(Reading::Firmware(format!("1.{}", numbers[0]))),
            (2, Question::Connected) => Ok(Reading::Connected(
                numbers.iter().map(|&number| number != 0).collect(),
            )),
            (0, _) => Err(Wrong::NotYet),
            _ => Err(Wrong::Other),
        }
    }

    fn is_no_answer_yet(no: Wrong) -> bool {
        no == Wrong::NotYet
    }

    fn firmware(reading: &Reading) -> Option<&str> {
        match reading {
            Reading::Firmware(firmware) => Some(firmware),
            Reading::Connected(_) => None,
        }
    }

    fn connected(model: &Description<Self>, answers: &[Answered<Self>]) -> Option<Vec<String>> {
        let there = answers.iter().find_map(|(_, reading)| match reading {
            Ok(Reading::Connected(there)) => Some(there),
            Ok(Reading::Firmware(_)) | Err(_) => None,
        })?;
        let zones = model.zones.iter().zip(there).filter(|(_, there)| **there);
        Some(zones.map(|(zone, _)| zone.id.clone()).collect())
    }

    fn paint(_: &Description<Self>, parts: Parts) -> Vec<Packet> {
        let one = |(zone, color): &(&model::Zone, family::Color)| {
            packet(0x0f, LIGHT, &[0, 0, zone.rows.0, color.red])
        };
        parts.iter().map(one).collect()
    }
}

const FILE: &str = r#"
id = "toy-hub"
maker = "Toys"
name = "Hub"
kind = "lighting-controller"
software = "razer-synapse"
support = "reported"
usb = ["1532:ff01"]
firmware = ["1.3"]
evidence = "nothing"
groups = ["information", "color-frame"]
variant = { connectors = 3 }
collection = [{ interface = 0, usages = ["0001:0000"], feature = 91, numbered = false }]
zone = [
    { id = "one", label = "One", rows = [0, 0], columns = [0, 0] },
    { id = "two", label = "Two", rows = [1, 1], columns = [0, 0] },
    { id = "three", label = "Three", rows = [2, 2], columns = [0, 0] },
]
"#;

pub fn answer(question: &[u8], connected: [u8; 3]) -> Vec<u8> {
    let mut answer = question.to_vec();
    answer[1] = 2;
    answer[2..6].copy_from_slice(b"CHIP");
    let numbers = if question[8] == FIRMWARE {
        [3, 0, 0]
    } else {
        connected
    };
    answer[NUMBERS..NUMBERS + 3].copy_from_slice(&numbers);
    answer
}

pub fn hub(connected: [u8; 3]) -> Pretend {
    let reports = Reports {
        usage: (0x01, 0x00),
        feature: 91,
        ..Reports::default()
    };
    let hub = Pretend::new(TOY, 0, reports);
    hub.answers(move |question| answer(question, connected));
    hub
}

pub type Told = Arc<Mutex<Vec<Exchange<Wrong>>>>;

pub fn open(hub: &Pretend) -> (family::Session<Hub, ReadOnly>, Told) {
    let models = Models::made_up(&[("1532-ff01.toml", FILE)]).unwrap();
    let devices = Computer::with(std::slice::from_ref(hub));
    let lease = devices.lease(TOY).unwrap();
    let told = Told::default();
    let into = told.clone();
    let tell = Arc::new(move |news| {
        if let News::Exchange(exchange) = news {
            into.lock().unwrap().push(exchange);
        }
    });
    let session = family::Session::open(&models, &lease, &Stop::new(), tell);
    (session.unwrap(), told)
}

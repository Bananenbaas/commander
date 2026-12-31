// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::indexing_slicing, clippy::unwrap_used)]

use hid::{Checks, Gate, Guarded, Kind, Need, Packet, ReadOnly, ReadWrite, Unlocked};
use model::{Cell, Collection, Description, Family, Model, Shape, Support, UsbId, Zone};

pub const DEVICE: UsbId = UsbId {
    vendor: 0x1532,
    product: 1,
};

#[derive(Clone, Debug)]
pub struct Toy;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Group {
    Look,
    Paint,
    Keep,
}

impl Family for Toy {
    type Group = Group;
    type Variant = ();

    const VENDOR: u16 = DEVICE.vendor;
    const ZONES: &'static [&'static str] = &["logo"];
    const SOFTWARE: &'static [&'static str] = &["razer-synapse", "nobodys"];

    fn only_reads(group: Group) -> bool {
        group == Group::Look
    }

    fn is_stored(group: Group) -> bool {
        group == Group::Keep
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (1, 2)
    }
}

#[derive(Debug)]
pub struct Says(pub Option<Need<Group>>);

impl Gate for Says {
    type Family = Toy;
    type Firmware = str;

    fn look(&self, _packet: &Packet) -> Option<Need<Group>> {
        self.0.clone()
    }
}

impl Guarded for Toy {
    type Gate = Says;
}

pub fn yes(group: Group, columns: &[u8]) -> Says {
    let cells = columns.iter().map(|&column| Cell { row: 0, column });
    Says(Some(Need {
        group,
        cells: cells.collect(),
    }))
}

pub fn model(support: Support, groups: &[Group]) -> Model<Toy> {
    let description = Description {
        id: "toy-1".into(),
        maker: "Toy".into(),
        name: "One".into(),
        shape: Shape::Mouse,
        software: "razer-synapse".into(),
        support,
        usb: vec![DEVICE],
        firmware: vec!["1.3".into()],
        evidence: "a page".into(),
        variant: (),
        groups: groups.to_vec(),
        collections: vec![Collection {
            interface: Some(3),
            usages: vec![(0x0c, 0x01)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![Zone {
            id: "logo".into(),
            label: "Logo".into(),
            rows: (0, 0),
            columns: (0, 0),
        }],
        untried: Vec::new(),
    };
    Model::new(description).unwrap()
}

pub fn reading(gate: Says) -> Checks<Says, ReadOnly> {
    let both = [Group::Look, Group::Paint];
    Checks::new(gate, model(Support::Reported, &both), DEVICE).unwrap()
}

pub fn changing(gate: Says) -> Checks<Says, ReadWrite> {
    match reading(gate).unlock("1.3") {
        Unlocked::ReadWrite(checks) => checks,
        Unlocked::ReadOnly(_) => panic!("still read only"),
    }
}

pub fn packet(start: &[u8]) -> Packet {
    let mut bytes = vec![0; 7];
    bytes.extend(start);
    bytes.resize(91, 0);
    Packet::new(Kind::Feature, bytes)
}

pub fn firmware() -> Packet {
    packet(&[0x00, 0x81])
}

pub fn show() -> Packet {
    packet(&[0x0f, 0x02, 0x00, 0x00, 0x08])
}

pub fn answered(question: &[u8]) -> Vec<u8> {
    let mut answer = question.to_vec();
    answer[1] = 2;
    answer
}

// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Collection, Description, Family, Shape, Software, Support, UsbId, Zone};

#[derive(Clone, Debug)]
pub struct Toy;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Group {
    Look,
    Paint,
}

impl Family for Toy {
    type Group = Group;
    type Variant = ();

    const VENDOR: u16 = 0x1234;

    fn only_reads(group: Group) -> bool {
        match group {
            Group::Look => true,
            Group::Paint => false,
        }
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (2, 10)
    }
}

pub fn zone(id: &str, rows: (u8, u8), columns: (u8, u8)) -> Zone {
    Zone {
        id: id.into(),
        label: "A part".into(),
        rows,
        columns,
    }
}

pub fn reported() -> Description<Toy> {
    Description {
        id: "toy-1".into(),
        maker: "Toy".into(),
        name: "One".into(),
        shape: Shape::Mouse,
        software: Software::RazerSynapse,
        support: Support::Reported,
        usb: vec![UsbId {
            vendor: Toy::VENDOR,
            product: 1,
        }],
        firmware: vec!["1.3".into()],
        evidence: "a page".into(),
        variant: (),
        groups: vec![Group::Look, Group::Paint],
        collections: vec![Collection {
            interface: 3,
            usages: vec![(0x0c, 0x01)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![zone("logo", (0, 0), (0, 1)), zone("strip", (0, 1), (2, 9))],
    }
}

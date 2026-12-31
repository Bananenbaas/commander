// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code)]

use model::{Collection, Description, Family, Shape, Support, UsbId, Zone};
use serde::{Deserialize, Deserializer};

#[derive(Clone, Debug)]
pub struct Toy;

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Group {
    Look,
    Paint,
    #[serde(skip)]
    Keep,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Variant {
    pub wide: bool,
    #[serde(default, deserialize_with = "optional")]
    pub color: Option<Color>,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Color {
    Red,
}

fn optional<'de, D: Deserializer<'de>>(from: D) -> Result<Option<Color>, D::Error> {
    model::word(from).map(Some)
}

impl Family for Toy {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = 0x1234;
    const ZONES: &'static [&'static str] = &["logo", "strip"];
    const SOFTWARE: &'static [&'static str] = &["toy-center", "toy-hub"];

    fn only_reads(group: Group) -> bool {
        match group {
            Group::Look => true,
            Group::Paint | Group::Keep => false,
        }
    }

    fn is_stored(group: Group) -> bool {
        group == Group::Keep
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (2, if variant.wide { 10 } else { 5 })
    }

    fn mistake_in_a_zone(zone: &Zone) -> Option<(&'static str, &'static str)> {
        let good = zone.id != "strip" || zone.columns.0 >= 2;
        (!good).then_some(("columns", "a strip starts at column 2"))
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
        software: "toy-center".into(),
        support: Support::Reported,
        usb: vec![UsbId {
            vendor: Toy::VENDOR,
            product: 1,
        }],
        firmware: vec!["1.3".into()],
        evidence: "a page".into(),
        variant: Variant {
            wide: true,
            color: None,
        },
        groups: vec![Group::Look, Group::Paint],
        collections: vec![Collection {
            interface: Some(3),
            usages: vec![(0x0c, 0x01)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![zone("logo", (0, 0), (0, 1)), zone("strip", (0, 1), (2, 9))],
        untried: Vec::new(),
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

use serde::Deserialize;

use crate::Variant;

#[derive(Clone, Debug)]
pub struct Razer;

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Group {
    Information,
    ColorFrame,
}

impl model::Family for Razer {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = 0x1532;
    const ZONES: &'static [&'static str] = &["keys", "logo", "strip", "wheel"];

    fn only_reads(group: Group) -> bool {
        match group {
            Group::Information => true,
            Group::ColorFrame => false,
        }
    }

    fn is_stored(group: Group) -> bool {
        match group {
            Group::Information | Group::ColorFrame => false,
        }
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (variant.frame.rows(), variant.frame.columns())
    }
}

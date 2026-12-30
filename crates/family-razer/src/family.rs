// SPDX-License-Identifier: GPL-2.0-or-later

use crate::Variant;

#[derive(Clone, Debug)]
pub struct Razer;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Group {
    Information,
    ColorFrame,
}

impl model::Family for Razer {
    type Group = Group;
    type Variant = Variant;

    const VENDOR: u16 = 0x1532;

    fn only_reads(group: Group) -> bool {
        match group {
            Group::Information => true,
            Group::ColorFrame => false,
        }
    }

    fn rows_and_columns(variant: Variant) -> (u8, u8) {
        (variant.frame.rows(), variant.frame.columns())
    }
}

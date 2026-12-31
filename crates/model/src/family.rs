// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt::Debug;

pub trait Family: Clone + Debug {
    type Group: Copy + Debug + Eq;
    type Variant: Copy + Debug + Eq;

    const VENDOR: u16;
    const ZONES: &'static [&'static str];
    const SOFTWARE: &'static [&'static str];

    fn only_reads(group: Self::Group) -> bool;

    fn is_stored(group: Self::Group) -> bool;

    fn rows_and_columns(variant: Self::Variant) -> (u8, u8);

    fn mistake_in(_variant: Self::Variant) -> Option<&'static str> {
        None
    }
}

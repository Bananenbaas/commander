// SPDX-License-Identifier: GPL-2.0-or-later

use serde::Deserialize;

use crate::{Frame, QuestionList, Variant};

const NOT_TOGETHER: &str = "`questions` and `frame` don't belong together. The questions \
     `basilisk-v3` go with the frame `1-row-of-11`, and `blackwidow-v4` with `8-rows-of-23`";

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

    fn mistake_in(variant: Variant) -> Option<&'static str> {
        match (variant.questions, variant.frame) {
            (QuestionList::BasiliskV3, Frame::OneRowOf11)
            | (QuestionList::BlackWidowV4, Frame::EightRowsOf23) => None,
            (QuestionList::BasiliskV3, Frame::EightRowsOf23)
            | (QuestionList::BlackWidowV4, Frame::OneRowOf11) => Some(NOT_TOGETHER),
        }
    }
}

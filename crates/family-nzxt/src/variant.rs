// SPDX-License-Identifier: GPL-2.0-or-later

use serde::Deserialize;

pub(crate) const MOST_CHANNELS: u8 = 6;

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Variant {
    pub channels: u8,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Question {
    Firmware,
    Connected { channels: u8 },
}

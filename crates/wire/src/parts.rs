// SPDX-License-Identifier: GPL-2.0-or-later

use serde::{Deserialize, Serialize};

use crate::numbers::{Color, Percent};
use crate::object::{list, object_there};
use crate::{EffectName, Scope};

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Nothing {}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(tag = "part", rename_all = "snake_case", deny_unknown_fields)]
pub enum Part {
    Lighting {
        v: u8,
        scope: Scope,
        #[serde(deserialize_with = "list")]
        zones: Vec<Zone>,
        #[serde(deserialize_with = "list")]
        effects: Vec<Effect>,
    },
    Buttons {
        v: u8,
        scope: Scope,
        rows: u8,
        columns: u8,
        #[serde(
            default,
            deserialize_with = "object_there",
            skip_serializing_if = "Option::is_none"
        )]
        picture: Option<PictureSize>,
    },
    Screen {
        v: u8,
        scope: Scope,
        brightness: bool,
    },
    Battery {
        v: u8,
    },
    Dpi {
        v: u8,
        scope: Scope,
        most: u32,
    },
    Software {
        v: u8,
    },
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Zone {
    pub id: String,
    pub label: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub untried: bool,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Effect {
    pub id: EffectName,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub colors: u8,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub brightness: bool,
}

fn is_zero(number: &u8) -> bool {
    *number == 0
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct PictureSize {
    pub width: u16,
    pub height: u16,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(tag = "part", rename_all = "snake_case", deny_unknown_fields)]
pub enum PartNow {
    Battery { percent: Percent, charging: bool },
    Dpi { x: u32, y: u32 },
    Lighting { zones: Vec<String> },
}

impl PartNow {
    pub const NAMES: &[&str] = &["battery", "dpi", "lighting"];
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(tag = "part", rename_all = "snake_case", deny_unknown_fields)]
pub enum PartWanted {
    Lighting {
        #[serde(deserialize_with = "list")]
        zones: Vec<ZoneWanted>,
    },
    Screen {
        brightness: Percent,
    },
}

impl PartWanted {
    pub const NAMES: &[&str] = &["lighting", "screen"];
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct ZoneWanted {
    pub id: String,
    pub effect: EffectName,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub colors: Vec<Color>,
    #[serde(
        default,
        deserialize_with = "crate::object::there",
        skip_serializing_if = "Option::is_none"
    )]
    pub brightness: Option<Percent>,
}

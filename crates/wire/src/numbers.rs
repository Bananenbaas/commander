// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;

use serde::{Deserialize, Serialize};

use crate::limits;

macro_rules! ranged {
    ($name:ident: $kind:ty, $least:expr, $most:expr) => {
        #[derive(Clone, Copy, Debug, Deserialize, Eq, Ord, PartialEq, PartialOrd, Serialize)]
        #[serde(try_from = "u64")]
        pub struct $name($kind);

        impl $name {
            pub fn new(number: $kind) -> Option<Self> {
                let range = $least..=$most;
                range.contains(&number).then_some(Self(number))
            }

            pub fn get(self) -> $kind {
                self.0
            }
        }

        impl TryFrom<u64> for $name {
            type Error = String;

            fn try_from(number: u64) -> Result<Self, String> {
                let known = <$kind>::try_from(number).ok().and_then(Self::new);
                known.ok_or_else(|| {
                    let (least, most): ($kind, $kind) = ($least, $most);
                    format!("{number} isn't a number from {least} to {most}")
                })
            }
        }
    };
}

ranged!(Count: u64, 1, limits::NUMBER);
ranged!(Number: u64, 0, limits::NUMBER);
ranged!(Within: u32, 1, limits::WITHIN);
ranged!(Percent: u8, 0, 100);

impl Within {
    pub(crate) fn at_most(ms: u32) -> Self {
        Self(ms.clamp(1, limits::WITHIN))
    }
}

macro_rules! as_text {
    ($name:ident) => {
        impl TryFrom<String> for $name {
            type Error = String;

            fn try_from(text: String) -> Result<Self, String> {
                Self::parse(&text).ok_or_else(|| format!("{text:.40} isn't a {}", Self::WHAT))
            }
        }

        impl From<$name> for String {
            fn from(from: $name) -> Self {
                from.to_string()
            }
        }
    };
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, Ord, PartialEq, PartialOrd, Serialize)]
#[serde(try_from = "String", into = "String")]
pub struct Unit(u32);

impl Unit {
    const WHAT: &str = "device number, such as u3";

    pub fn new(number: u32) -> Option<Self> {
        (number > 0).then_some(Self(number))
    }

    fn parse(text: &str) -> Option<Self> {
        let digits = text.strip_prefix('u')?;
        let unit = Self::new(digits.parse().ok()?)?;
        (unit.to_string() == text).then_some(unit)
    }
}

impl fmt::Display for Unit {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "u{}", self.0)
    }
}

as_text!(Unit);

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct Use {
    pub unit: Unit,
    pub r#gen: Count,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(try_from = "String", into = "String")]
pub struct Color {
    pub red: u8,
    pub green: u8,
    pub blue: u8,
}

impl Color {
    const WHAT: &str = "color, such as #ff8800";

    fn parse(text: &str) -> Option<Self> {
        let number = u32::from_str_radix(text.strip_prefix('#')?, 16).ok()?;
        let [_, red, green, blue] = number.to_be_bytes();
        let color = Self { red, green, blue };
        (color.to_string() == text).then_some(color)
    }
}

impl fmt::Display for Color {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "#{:02x}{:02x}{:02x}", self.red, self.green, self.blue)
    }
}

as_text!(Color);

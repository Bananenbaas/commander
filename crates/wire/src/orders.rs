// SPDX-License-Identifier: GPL-2.0-or-later

use serde::{Deserialize, Serialize};
use serde_json::value::{RawValue, to_raw_value};

use crate::numbers::Count;
use crate::object::{list, parse};
use crate::{Bytes, CallName, Control, Level, Nothing, PartWanted, Why, limits};

macro_rules! messages {
    ($list:ident by $names:ident { $($name:ident($body:ty)),+ $(,)? }) => {
        #[derive(Clone, Debug, Eq, PartialEq)]
        pub enum $list {
            $($name($body)),+
        }

        impl $list {
            pub fn name(&self) -> $names {
                match self {
                    $(Self::$name(_) => $names::$name),+
                }
            }

            pub(crate) fn read(name: $names, text: &str) -> Result<Self, serde_json::Error> {
                match name {
                    $($names::$name => parse::<$body>(text).map(Self::$name)),+
                }
            }

            pub(crate) fn body(&self) -> Result<Box<RawValue>, serde_json::Error> {
                match self {
                    $(Self::$name(body) => to_raw_value(body)),+
                }
            }
        }
    };
}
pub(crate) use messages;

messages!(Order by CallName {
    Hello(Hello),
    Ping(Nothing),
    Stop(Stop),
    Sleep(Nothing),
    Wake(Nothing),
    DevicesChanged(Changed),
    Use(Nothing),
    Release(Nothing),
    Apply(Wanted),
    Picture(Picture),
    Save(Wanted),
    Down(Key),
    Read(Nothing),
    Pause(Nothing),
    Resume(Nothing),
    Blob(Piece),
    Keep(Piece),
});

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Hello {
    pub protocol: u32,
    pub log: Level,
    pub families: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub skip: Vec<String>,
}

impl Hello {
    pub(crate) fn other_protocol(text: &str) -> Option<u32> {
        #[derive(Deserialize)]
        struct Only {
            protocol: u32,
        }
        let only: Only = parse(text).ok()?;
        (only.protocol != limits::PROTOCOL).then_some(only.protocol)
    }
}

#[derive(Clone, Debug, Default, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Changed {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub skip: Vec<String>,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Stop {
    pub why: Why,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Wanted {
    pub rev: Count,
    #[serde(deserialize_with = "list")]
    pub parts: Vec<PartWanted>,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Picture {
    pub index: u16,
    pub data: Bytes,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Key {
    pub control: Control,
    pub index: u16,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(try_from = "AnyPiece")]
pub struct Piece {
    pub name: String,
    pub piece: u8,
    pub of: u8,
    pub data: Bytes,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct AnyPiece {
    name: String,
    piece: u8,
    of: u8,
    data: Bytes,
}

impl TryFrom<AnyPiece> for Piece {
    type Error = String;

    fn try_from(any: AnyPiece) -> Result<Self, String> {
        let AnyPiece {
            name,
            piece,
            of,
            data,
        } = any;
        if piece == 0 || piece > of || of > limits::PIECES {
            let most = limits::PIECES;
            return Err(format!("piece {piece} of {of}, with {most} at most"));
        }
        Ok(Self {
            name,
            piece,
            of,
            data,
        })
    }
}

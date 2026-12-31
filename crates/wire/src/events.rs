// SPDX-License-Identifier: GPL-2.0-or-later

use serde::{Deserialize, Serialize};
use serde_json::value::{RawValue, to_raw_value};

use crate::numbers::{Count, Number, Unit, Use};
use crate::object::{list, parse, there};
use crate::orders::messages;
use crate::{Access, Control, EventName, Kind, Level, Nothing, Part, PartNow, State, Thread};

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Event {
    pub subject: Subject,
    pub report: Report,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Subject {
    Program,
    Unit(Unit, Count),
    Use(Use, Count),
}

messages!(Report by EventName {
    Log(Log),
    Health(Health),
    Fault(Fault),
    Found(Found),
    Gone(Nothing),
    Status(Status),
    Press(Press),
    Progress(Progress),
});

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Log {
    pub level: Level,
    pub text: String,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Health {
    pub memory: Number,
    pub handles: u32,
    pub threads: u32,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Fault {
    pub thread: Thread,
    pub detail: String,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Found {
    pub key: String,
    pub family: String,
    pub maker: String,
    pub name: String,
    pub kind: Kind,
    pub usb: String,
    pub access: Access,
    #[serde(
        default,
        deserialize_with = "there",
        skip_serializing_if = "Option::is_none"
    )]
    pub software: Option<Software>,
    #[serde(deserialize_with = "list")]
    pub parts: Vec<Part>,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Software {
    pub name: String,
    pub stays: bool,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Status {
    pub state: State,
    #[serde(deserialize_with = "list")]
    pub reasons: Vec<Reason>,
    #[serde(
        default,
        deserialize_with = "there",
        skip_serializing_if = "Option::is_none"
    )]
    pub rev: Option<Count>,
    #[serde(
        default,
        deserialize_with = "there",
        skip_serializing_if = "Option::is_none"
    )]
    pub firmware: Option<String>,
    #[serde(deserialize_with = "list")]
    pub parts: Vec<PartNow>,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(tag = "reason", rename_all = "snake_case", deny_unknown_fields)]
pub enum Reason {
    MakerSoftware { name: String },
    WindowsLighting {},
    TwoAlike {},
    Firmware {},
    Shape {},
    NotIdentified {},
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Press {
    pub control: Control,
    pub index: u16,
    pub down: bool,
    pub at: Number,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Progress {
    pub rev: Count,
    pub done: u32,
    pub of: u32,
}

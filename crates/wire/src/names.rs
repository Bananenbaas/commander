// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;

use serde::de::Error;
use serde::{Deserialize, Deserializer, Serialize};

use crate::Side;
use crate::numbers::Within;

macro_rules! names {
    ($list:ident { $($name:ident = $word:literal),+ $(,)? }) => {
        #[derive(Clone, Copy, Debug, Eq, Ord, PartialEq, PartialOrd, Serialize)]
        pub enum $list {
            $(#[serde(rename = $word)] $name),+
        }

        impl $list {
            pub const ALL: &[Self] = &[$(Self::$name),+];

            pub fn word(self) -> &'static str {
                match self {
                    $(Self::$name => $word),+
                }
            }

            pub fn parse(word: &str) -> Option<Self> {
                Self::ALL.iter().copied().find(|one| one.word() == word)
            }
        }

        impl<'de> Deserialize<'de> for $list {
            fn deserialize<D: Deserializer<'de>>(from: D) -> Result<Self, D::Error> {
                let word = String::deserialize(from)?;
                let wrong = || format!("no {} is called {word:.40}", stringify!($list));
                Self::parse(&word).ok_or_else(|| D::Error::custom(wrong()))
            }
        }

        impl fmt::Display for $list {
            fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
                f.write_str(self.word())
            }
        }
    };
}

names!(CallName {
    Hello = "hello",
    Ping = "ping",
    Stop = "stop",
    Sleep = "sleep",
    Wake = "wake",
    DevicesChanged = "devices_changed",
    Use = "use",
    Release = "release",
    Apply = "apply",
    Picture = "picture",
    Save = "save",
    Down = "down",
    Read = "read",
    Pause = "pause",
    Resume = "resume",
    Blob = "blob",
    Keep = "keep",
});

names!(EventName {
    Log = "log",
    Health = "health",
    Fault = "fault",
    Found = "found",
    Gone = "gone",
    Status = "status",
    Press = "press",
    Progress = "progress",
});

names!(Code {
    Held = "held",
    NotConnected = "not_connected",
    NoAnswer = "no_answer",
    Refused = "refused",
    NotAllowed = "not_allowed",
    TooLate = "too_late",
    Busy = "busy",
    Stopping = "stopping",
    BadArgs = "bad_args",
    Failed = "failed",
    Protocol = "protocol",
    OtherCopy = "other_copy",
});

names!(State {
    Opening = "opening",
    Ready = "ready",
    Held = "held",
    Silent = "silent",
    Refused = "refused",
    Paused = "paused",
    Failed = "failed",
    Stopping = "stopping",
    StillStopping = "still_stopping",
    Closed = "closed",
});

names!(ReasonName {
    MakerSoftware = "maker_software",
    WindowsLighting = "windows_lighting",
    TwoAlike = "two_alike",
    Firmware = "firmware",
    Shape = "shape",
    NotIdentified = "not_identified",
});

names!(PartName {
    Lighting = "lighting",
    Buttons = "buttons",
    Screen = "screen",
    Battery = "battery",
    Dpi = "dpi",
    Software = "software",
});

names!(Why {
    Quit = "quit",
    Update = "update",
    SessionEnd = "session_end",
});

names!(Outcome {
    Stored = "stored",
    Changed = "changed",
    PutBack = "put_back",
    Unknown = "unknown",
});

names!(Level {
    Error = "error",
    Warning = "warning",
    Info = "info",
    Debug = "debug",
});

names!(Thread {
    Reader = "reader",
    Writer = "writer",
    Router = "router",
    Device = "device",
});

names!(Access {
    Read = "read",
    Write = "write",
});

names!(Kind {
    Keyboard = "keyboard",
    Mouse = "mouse",
    Keypad = "keypad",
    LightingController = "lighting_controller",
});

names!(Scope {
    Profile = "profile",
    Device = "device",
});

names!(EffectName {
    Color = "color",
    Off = "off",
});

names!(Control { Key = "key" });

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum About {
    Program,
    Unit,
    Use,
}

impl CallName {
    pub fn from(self) -> Side {
        if self == Self::Keep {
            Side::Rust
        } else {
            Side::Go
        }
    }

    pub fn about(self) -> About {
        match self {
            Self::Hello
            | Self::Ping
            | Self::Stop
            | Self::Sleep
            | Self::Wake
            | Self::DevicesChanged => About::Program,
            Self::Use
            | Self::Release
            | Self::Apply
            | Self::Picture
            | Self::Save
            | Self::Down
            | Self::Read
            | Self::Pause
            | Self::Resume
            | Self::Blob
            | Self::Keep => About::Use,
        }
    }

    pub fn within(self) -> Within {
        Within::at_most(match self {
            Self::Hello => 15_000,
            Self::Ping | Self::Stop => 1000,
            Self::Sleep => 1500,
            Self::Use | Self::Picture | Self::Blob => 2000,
            Self::Apply => 10_000,
            Self::Save => 180_000,
            Self::Down => 100,
            Self::Wake
            | Self::DevicesChanged
            | Self::Release
            | Self::Read
            | Self::Pause
            | Self::Resume
            | Self::Keep => 5000,
        })
    }
}

impl EventName {
    pub fn abouts(self) -> &'static [About] {
        match self {
            Self::Log | Self::Health => &[About::Program],
            Self::Fault => &[About::Program, About::Use],
            Self::Found | Self::Gone => &[About::Unit],
            Self::Status | Self::Press | Self::Progress => &[About::Use],
        }
    }
}

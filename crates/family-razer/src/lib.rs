// SPDX-License-Identifier: GPL-2.0-or-later

#[cfg(test)]
extern crate self as family_razer;

mod answer;
mod family;
mod gate;
mod may_change;
mod models;
pub mod packet;
mod session;
mod variant;

#[cfg(test)]
#[path = "../tests/common/mod.rs"]
mod common;
#[cfg(test)]
mod gate_tests;
#[cfg(test)]
mod session_tests;

#[cfg(doctest)]
#[doc = include_str!("../../../docs/code/rust/what-does-not-compile.md")]
pub struct WhatDoesNotCompile;

pub use answer::{Reading, Wrong, read, taken};
pub use family::{Group, Razer};
pub use gate::RazerGate;
pub use models::{Models, NoChecks, checks, descriptions};
pub use session::{
    Answered, Exchange, Heard, Look, May, News, NoSession, NoTry, Session, Tell, Trouble,
    packets_of,
};
pub use variant::{Frame, Light, Question, QuestionList, Variant};

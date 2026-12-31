// SPDX-License-Identifier: GPL-2.0-or-later

#[cfg(test)]
extern crate self as family_razer;

mod answer;
mod brand;
mod gate;
mod may_change;
mod models;
pub mod packet;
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

use hid::Packet;
use model::Description;

pub use answer::{Reading, Wrong, read, taken};
pub use brand::Razer;
pub use family::{Group, Look, NoChecks, NoSession, NoTry};
pub use gate::RazerGate;
pub use models::{checks, descriptions};
pub use variant::{Frame, Light, Question, QuestionList, Variant};

pub type Models = family::Models<Razer>;
pub type Session<M> = family::Session<Razer, M>;
pub type May = family::May<Razer>;
pub type Trouble = family::Trouble<Wrong>;
pub type Answered = family::Answered<Razer>;
pub type Tell = family::Tell<Wrong>;
pub type News = family::News<Wrong>;
pub type Exchange = family::Exchange<Wrong>;
pub type Heard = family::Heard<Wrong>;

pub fn packets_of(
    model: &Description<Razer>,
    parts: &[(&str, Look)],
) -> Result<Vec<Packet>, Trouble> {
    family::packets_of(model, parts)
}

// SPDX-License-Identifier: GPL-2.0-or-later

#[cfg(test)]
extern crate self as family_razer;

mod answer;
mod family;
mod gate;
mod models;
pub mod packet;
mod variant;

#[cfg(test)]
mod gate_tests;

#[cfg(doctest)]
#[doc = include_str!("../../../docs/code/rust/what-does-not-compile.md")]
pub struct WhatDoesNotCompile;

pub use answer::{Reading, Wrong, read};
pub use family::{Group, Razer};
pub use gate::RazerGate;
pub use models::{NoChecks, checks, descriptions};
pub use variant::{Frame, Light, Question, QuestionList, Variant};

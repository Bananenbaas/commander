// SPDX-License-Identifier: GPL-2.0-or-later

#[cfg(test)]
extern crate self as family_razer;

mod family;
mod gate;
pub mod packet;
mod variant;

#[cfg(test)]
mod gate_tests;

pub use family::{Group, Razer};
pub use gate::RazerGate;
pub use variant::{Frame, Light, Question, QuestionList, Variant};

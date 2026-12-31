// SPDX-License-Identifier: GPL-2.0-or-later

mod answer;
mod brand;
mod gate;
mod may_change;
mod models;
pub mod packet;
mod variant;

#[cfg(test)]
extern crate self as family_nzxt;

#[cfg(test)]
#[path = "../tests/common/mod.rs"]
mod common;
#[cfg(test)]
mod gate_tests;

pub use answer::{Reading, Wrong, read};
pub use brand::Nzxt;
pub use family::Group;
pub use gate::NzxtGate;
pub use models::descriptions;
pub use variant::{Question, Variant};

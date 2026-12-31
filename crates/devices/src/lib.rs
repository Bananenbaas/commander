// SPDX-License-Identifier: GPL-2.0-or-later

#![deny(clippy::print_stdout)]

mod alone;
mod desk;
mod echo;
mod family;
mod hands;
mod job;
mod lister;
mod maker;
mod outbox;
mod places;
mod program;
mod router;
mod threads;
mod worker;

#[cfg(test)]
mod caller_tests;
#[cfg(test)]
mod hands_tests;
#[cfg(test)]
mod lists_tests;
#[cfg(test)]
mod orders_tests;
#[cfg(test)]
mod rules_tests;
#[cfg(test)]
mod search_tests;
#[cfg(test)]
mod seeds_tests;
#[cfg(test)]
mod world_tests;

pub use crate::family::FamilyMaker;
pub use alone::{NotAlone, of_this_computer};
pub use maker::{Device, Halt, Life, Maker, Plugged, SILENCE, Until, Values, What};
pub use program::{Ended, Program, run};

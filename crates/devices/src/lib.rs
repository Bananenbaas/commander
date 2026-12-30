// SPDX-License-Identifier: GPL-2.0-or-later

#![deny(clippy::print_stdout)]

mod alone;
mod desk;
mod echo;
mod hands;
mod job;
mod maker;
mod outbox;
mod places;
mod program;
mod razer;
mod router;
mod threads;
mod worker;
mod writes;

pub use alone::{NotAlone, of_this_computer};
pub use maker::{Device, Halt, Life, Maker, Plugged, Until, Values, What};
pub use program::{Ended, Program, run};

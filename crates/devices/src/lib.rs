// SPDX-License-Identifier: GPL-2.0-or-later

#![deny(clippy::print_stdout)]

mod alone;
mod echo;
mod outbox;
mod program;
mod router;
mod threads;

pub use alone::{Held, NotAlone};
pub use program::{Ended, Program, run};

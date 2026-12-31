// SPDX-License-Identifier: GPL-2.0-or-later

mod computer;
mod handle;
pub mod nzxt;
mod pretend;
pub mod razer;

pub use computer::Computer;
pub use pretend::{Early, Fault, Pretend, Until};

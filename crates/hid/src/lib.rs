// SPDX-License-Identifier: GPL-2.0-or-later

pub mod border;
mod checks;
#[cfg(any(not(windows), test))]
mod elsewhere;
mod find;
mod lease;
mod line;
mod looks;
mod makers;
mod packet;
mod port;
mod programs;
mod stop;
mod transfer;
mod watch;
#[cfg(windows)]
mod win;

pub use border::{Course, Failure, Handed, Listed, NotAlone, Reports, Setting, Spot};
pub use checks::{
    Asking, Changing, Checks, Cleared, Gate, Guarded, Need, ReadOnly, ReadWrite, Refused, Unlocked,
};
#[cfg(not(windows))]
pub use elsewhere::{says_what_it_worked_on, works_on};
pub use find::{Connection, connection, find, is_there_twice};
pub use lease::{
    Devices, Lease, Taken, Tells, everything_of_this_computer, programs_of_this_computer,
};
pub use line::Pace;
pub use makers::of_the_maker;
pub use packet::{Kind, Packet};
pub use port::{Answer, NotOpened, Opened, Port, SendError, Series, Unfinished};
pub use programs::Program;
pub use stop::Stop;
pub use watch::{InUse, Lighting};
#[cfg(windows)]
pub use win::{says_what_it_worked_on, works_on};

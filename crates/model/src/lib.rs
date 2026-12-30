// SPDX-License-Identifier: GPL-2.0-or-later

mod description;
mod family;
mod file;
mod mistake;
mod read;
mod rights;
mod words;
mod zone;

pub use description::{Collection, Description, Model, Shape, Software, Support, UsbId};
pub use family::Family;
pub use file::word;
pub use mistake::Mistake;
pub use read::{WrongFile, read};
pub use rights::{NotTried, Rights};
pub use zone::{Cell, Zone};

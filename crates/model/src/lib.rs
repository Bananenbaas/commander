// SPDX-License-Identifier: GPL-2.0-or-later

mod description;
mod family;
mod mistake;
mod rights;
mod zone;

pub use description::{Collection, Description, Model, Shape, Software, Support, UsbId};
pub use family::Family;
pub use mistake::Mistake;
pub use rights::Rights;
pub use zone::{Cell, Zone};

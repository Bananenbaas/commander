// SPDX-License-Identifier: GPL-2.0-or-later

pub type Held = Box<dyn Send>;

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum NotAlone {
    OtherCopy,
    Failed(String),
}

pub fn claim() -> Result<Held, NotAlone> {
    Ok(Box::new(()))
}

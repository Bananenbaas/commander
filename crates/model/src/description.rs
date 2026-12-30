// SPDX-License-Identifier: GPL-2.0-or-later

use crate::{Family, Mistake, Zone, mistake};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct UsbId {
    pub vendor: u16,
    pub product: u16,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Shape {
    Keyboard,
    Mouse,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Software {
    RazerSynapse,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Support {
    Listed,
    Reported,
    Tested,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Collection {
    pub interface: u8,
    pub usages: Vec<(u16, u16)>,
    pub feature: u16,
    pub numbered: bool,
}

#[derive(Clone, Debug)]
pub struct Description<F: Family> {
    pub id: String,
    pub maker: String,
    pub name: String,
    pub shape: Shape,
    pub software: Software,
    pub support: Support,
    pub usb: Vec<UsbId>,
    pub firmware: Vec<String>,
    pub evidence: String,
    pub variant: F::Variant,
    pub groups: Vec<F::Group>,
    pub collections: Vec<Collection>,
    pub zones: Vec<Zone>,
}

#[derive(Clone, Debug)]
pub struct Model<F: Family>(Description<F>);

impl<F: Family> Model<F> {
    pub fn new(description: Description<F>) -> Result<Self, Mistake> {
        match mistake::first(&description) {
            Some(mistake) => Err(mistake),
            None => Ok(Self(description)),
        }
    }

    pub fn description(&self) -> &Description<F> {
        &self.0
    }
}

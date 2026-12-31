// SPDX-License-Identifier: GPL-2.0-or-later

use serde::Deserialize;

use crate::mistake::{self, Found};
use crate::{Family, Mistake, Zone};

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub struct UsbId {
    pub vendor: u16,
    pub product: u16,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Shape {
    Keyboard,
    Mouse,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum Software {
    RazerSynapse,
}

#[derive(Clone, Copy, Debug, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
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
        Self::checked(description).map_err(|wrong| wrong.0.mistake)
    }

    pub(crate) fn checked(
        description: Description<F>,
    ) -> Result<Self, Box<(Found, Description<F>)>> {
        match mistake::first(&description) {
            Some(found) => Err(Box::new((found, description))),
            None => Ok(Self(description)),
        }
    }

    pub fn description(&self) -> &Description<F> {
        &self.0
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(unsafe_code)]

mod dll;
mod failure;
mod file;
mod list;
mod name;
mod owned;
mod path;

#[cfg(test)]
mod pipe;
#[cfg(test)]
mod tests;

use crate::border::{Failure, Handle, Held, Listed, NotAlone, Place, System};

pub(crate) struct ThisComputer;

impl System for ThisComputer {
    fn list(&self) -> Result<Vec<Listed>, Failure> {
        list::list()
    }

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Ok(Box::new(file::File::open(place.text())?))
    }

    fn hold(&self, name: &str) -> Result<Box<dyn Held>, NotAlone> {
        Ok(Box::new(name::Name::hold(name)?))
    }
}

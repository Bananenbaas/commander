// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(unsafe_code)]

mod dll;
mod failure;
mod file;
mod list;
mod owned;
mod path;

#[cfg(test)]
mod pipe;
#[cfg(test)]
mod tests;

use crate::border::{Failure, Handle, Listed, Place, System};

pub(crate) struct ThisComputer;

impl System for ThisComputer {
    fn list(&self) -> Result<Vec<Listed>, Failure> {
        list::list()
    }

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Ok(Box::new(file::File::open(place.text())?))
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(unsafe_code)]

mod body;
mod dll;
mod failure;
mod file;
mod last_words;
mod lighting;
mod list;
mod name;
mod owned;
mod path;
mod programs;

pub use last_words::{says_what_it_worked_on, works_on};

#[cfg(test)]
mod pipe;
#[cfg(test)]
mod tests;

use model::UsbId;

use crate::border::{Failure, Handle, Held, Listed, NotAlone, Place, Setting, System};

pub(crate) struct ThisComputer;

impl ThisComputer {
    pub(crate) fn list_everything(&self) -> Result<Vec<Listed>, Failure> {
        list::list_everything()
    }
}

impl System for ThisComputer {
    fn list(&self, wanted: &[UsbId]) -> Result<Vec<Listed>, Failure> {
        list::list(wanted)
    }

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Ok(Box::new(file::File::open(place.text())?))
    }

    fn hold(&self, name: &str) -> Result<Box<dyn Held>, NotAlone> {
        Ok(Box::new(name::Name::hold(name)?))
    }

    fn programs(&self) -> Result<Vec<String>, Failure> {
        programs::programs()
    }

    fn lighting(&self, of: Option<&Place>) -> Result<Setting, Failure> {
        lighting::lighting(of.map(Place::text))
    }
}

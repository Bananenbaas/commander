// SPDX-License-Identifier: GPL-2.0-or-later

use crate::border::{Failure, Handle, Held, Listed, NotAlone, Place, System};

pub(crate) struct ThisComputer;

impl System for ThisComputer {
    fn list(&self) -> Result<Vec<Listed>, Failure> {
        Err(Failure::NotSupported)
    }

    fn open(&self, _place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Err(Failure::NotSupported)
    }

    fn hold(&self, _name: &str) -> Result<Box<dyn Held>, NotAlone> {
        Err(NotAlone::Failed(Failure::NotSupported))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_system_without_a_side_of_its_own_says_so() {
        let place = Place::new("/dev/hidraw0".into());
        assert_eq!(ThisComputer.list(), Err(Failure::NotSupported));
        assert_eq!(ThisComputer.open(&place).err(), Some(Failure::NotSupported));
        let held = ThisComputer.hold("a name").err();
        assert_eq!(held, Some(NotAlone::Failed(Failure::NotSupported)));
    }
}

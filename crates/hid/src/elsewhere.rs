// SPDX-License-Identifier: GPL-2.0-or-later

use crate::border::{Failure, Handle, Listed, Place, System};

pub(crate) struct ThisComputer;

impl System for ThisComputer {
    fn list(&self) -> Result<Vec<Listed>, Failure> {
        Err(Failure::NotSupported)
    }

    fn open(&self, _place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Err(Failure::NotSupported)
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
    }
}

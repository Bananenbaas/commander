// SPDX-License-Identifier: GPL-2.0-or-later

use model::UsbId;

use crate::border::{Failure, Handle, Held, Listed, NotAlone, Place, Setting, System};

#[cfg(not(windows))]
pub fn works_on<T>(_on: Option<UsbId>, work: impl FnOnce() -> T) -> T {
    work()
}

#[cfg(not(windows))]
pub fn says_what_it_worked_on() {}

pub(crate) struct ThisComputer;

#[cfg(not(windows))]
impl ThisComputer {
    pub(crate) fn list_everything(&self) -> Result<Vec<Listed>, Failure> {
        self.list(&[])
    }
}

impl System for ThisComputer {
    fn list(&self, _wanted: &[UsbId]) -> Result<Vec<Listed>, Failure> {
        Err(Failure::NotSupported)
    }

    fn open(&self, _place: &Place) -> Result<Box<dyn Handle>, Failure> {
        Err(Failure::NotSupported)
    }

    fn hold(&self, _name: &str) -> Result<Box<dyn Held>, NotAlone> {
        Err(NotAlone::Failed(Failure::NotSupported))
    }

    fn programs(&self) -> Result<Vec<String>, Failure> {
        Err(Failure::NotSupported)
    }

    fn lighting(&self, _of: Option<&Place>) -> Result<Setting, Failure> {
        Err(Failure::NotSupported)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_system_without_a_side_of_its_own_says_so() {
        let place = Place::new("/dev/hidraw0".into());
        assert_eq!(ThisComputer.list(&[]), Err(Failure::NotSupported));
        assert_eq!(ThisComputer.open(&place).err(), Some(Failure::NotSupported));
        assert_eq!(ThisComputer.programs(), Err(Failure::NotSupported));
        assert_eq!(ThisComputer.lighting(None), Err(Failure::NotSupported));
        let held = ThisComputer.hold("a name").err();
        assert_eq!(held, Some(NotAlone::Failed(Failure::NotSupported)));
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use model::UsbId;

use crate::border::{Failure, Listed, Place, Setting, System};
use crate::programs::Program;

const LAMP_ARRAY_PAGE: u16 = 0x59;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum InUse {
    Programs(Vec<&'static str>),
    UnknownPrograms(Failure),
    WindowsLighting,
    MaybeWindowsLighting,
    UnknownLighting(Failure),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Lighting {
    pub all: Setting,
    pub this: Setting,
}

pub(crate) struct Watch {
    system: Arc<dyn System>,
    programs: [&'static [Program]; 2],
    lamps: Vec<Place>,
    not_set_is_off: Arc<AtomicBool>,
}

impl Watch {
    pub(crate) fn new(
        system: &Arc<dyn System>,
        programs: [&'static [Program]; 2],
        lamps: Vec<Place>,
        not_set_is_off: &Arc<AtomicBool>,
    ) -> Self {
        Self {
            system: system.clone(),
            programs,
            lamps,
            not_set_is_off: not_set_is_off.clone(),
        }
    }

    pub(crate) fn free(&self) -> Result<(), InUse> {
        let running = self.system.programs().map_err(InUse::UnknownPrograms)?;
        let found = self.programs.map(|list| Program::running(&running, list));
        let found = found.concat();
        if !found.is_empty() {
            return Err(InUse::Programs(found));
        }
        for lighting in lighting(&*self.system, &self.lamps) {
            let lighting = lighting.map_err(InUse::UnknownLighting)?;
            match lighting.counts() {
                Setting::Off => {}
                Setting::On => return Err(InUse::WindowsLighting),
                Setting::NotSet if self.not_set_is_off.load(Ordering::SeqCst) => {}
                Setting::NotSet => return Err(InUse::MaybeWindowsLighting),
            }
        }
        Ok(())
    }
}

impl Lighting {
    fn counts(self) -> Setting {
        match self.this {
            Setting::NotSet => self.all,
            Setting::Off | Setting::On => self.this,
        }
    }
}

pub(crate) fn lamps(listed: &[Listed], usb: UsbId) -> Vec<Place> {
    let is_a_lamp = |one: &&Listed| {
        let reports = one.reports.as_ref();
        one.usb == usb && reports.is_some_and(|reports| reports.usage.0 == LAMP_ARRAY_PAGE)
    };
    let lamps = listed.iter().filter(is_a_lamp);
    lamps.map(|one| one.place().clone()).collect()
}

pub(crate) fn lighting(
    system: &dyn System,
    lamps: &[Place],
) -> impl Iterator<Item = Result<Lighting, Failure>> {
    lamps.iter().map(|place| {
        Ok(Lighting {
            all: system.lighting(None)?,
            this: system.lighting(Some(place))?,
        })
    })
}

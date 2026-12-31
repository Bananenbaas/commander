// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use crate::border::{Failure, Listed, Place, Setting, Spot, System};
use crate::lease::Signs;
use crate::looks::Looks;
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

#[derive(Clone)]
pub(crate) struct Watch {
    system: Arc<dyn System>,
    looks: Arc<Looks>,
    programs: [&'static [Program]; 2],
    lamps: Result<Vec<Place>, Failure>,
    not_set_is_off: Arc<AtomicBool>,
    signs: Signs,
}

impl Watch {
    pub(crate) fn new(
        system: &Arc<dyn System>,
        looks: &Arc<Looks>,
        programs: [&'static [Program]; 2],
        lamps: Result<Vec<Place>, Failure>,
        not_set_is_off: &Arc<AtomicBool>,
        signs: &Signs,
    ) -> Self {
        Self {
            system: system.clone(),
            looks: looks.clone(),
            programs,
            lamps,
            not_set_is_off: not_set_is_off.clone(),
            signs: signs.clone(),
        }
    }

    pub(crate) fn knows_its_lamps(&self) -> bool {
        self.lamps.is_ok()
    }

    pub(crate) fn free(&self) -> Result<(), InUse> {
        self.signs.after(|| self.looks())
    }

    fn looks(&self) -> Result<(), InUse> {
        let running = self.looks.programs().map_err(InUse::UnknownPrograms)?;
        let found = self.programs.map(|list| Program::running(&running, list));
        let found = found.concat();
        if !found.is_empty() {
            return Err(InUse::Programs(found));
        }
        let lamps = self.lamps.as_ref();
        let lamps = lamps.map_err(|&why| InUse::UnknownLighting(why))?;
        for lighting in lighting(&*self.system, lamps) {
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

pub(crate) fn lamps(listed: &[Listed], spot: &Spot) -> Result<Vec<Place>, Failure> {
    if listed.iter().any(|one| spot.may_have(one)) {
        return Err(Failure::Unreadable);
    }
    let mut lamps = Vec::new();
    for one in listed.iter().filter(|one| spot.has(one)) {
        let reports = one.reports.as_ref().ok_or(Failure::Unreadable)?;
        if reports.usage.0 == LAMP_ARRAY_PAGE {
            lamps.push(one.place().clone());
        }
    }
    Ok(lamps)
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

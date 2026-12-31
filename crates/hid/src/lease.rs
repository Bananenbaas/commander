// SPDX-License-Identifier: GPL-2.0-or-later

use std::slice;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};

use model::UsbId;

use crate::border::{Failure, Held, Line, Listed, NotAlone, Spot, System};
#[cfg(not(windows))]
use crate::elsewhere::ThisComputer;
use crate::find::{Connection, find, is_what_was_found};
use crate::looks::Looks;
use crate::makers::of_the_maker;
use crate::watch::{InUse, Lighting, Watch, lamps, lighting};
#[cfg(windows)]
use crate::win::ThisComputer;
use crate::{Checks, Gate, NotOpened, Pace, Port, Program, ReadOnly, Stop};

const NAME: &str = r"Local\Commander-Devices";

#[derive(Clone)]
pub struct Devices {
    system: Arc<dyn System>,
    looks: Arc<Looks>,
    taken: Arc<Mutex<Vec<Spot>>>,
    name: Option<Arc<dyn Held>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Taken;

pub struct Lease {
    system: Arc<dyn System>,
    looks: Arc<Looks>,
    only: Option<Connection>,
    others: &'static [Program],
    not_set_is_off: Arc<AtomicBool>,
    last: Mutex<Option<Watch>>,
    signs: Signs,
    owner: Arc<Owner>,
}

pub type Tells = dyn Fn() + Send + Sync;

#[derive(Clone, Default)]
pub(crate) struct Signs(Option<Arc<Tells>>);

struct Owner {
    spot: Spot,
    has_a_port: AtomicBool,
    taken: Arc<Mutex<Vec<Spot>>>,
    _name: Option<Arc<dyn Held>>,
}

pub(crate) struct OnlyPort(Arc<Owner>);

pub fn programs_of_this_computer() -> Result<Vec<String>, Failure> {
    ThisComputer.programs()
}

pub fn everything_of_this_computer() -> Result<Vec<Listed>, Failure> {
    ThisComputer.list_everything()
}

impl Devices {
    pub fn of_this_computer() -> Result<Self, NotAlone> {
        static OURS: Mutex<Option<Devices>> = Mutex::new(None);
        let mut ours = OURS.lock().unwrap_or_else(PoisonError::into_inner);
        if let Some(devices) = &*ours {
            return Ok(devices.clone());
        }
        let devices = Self::alone_on(Arc::new(ThisComputer), NAME)?;
        *ours = Some(devices.clone());
        Ok(devices)
    }

    pub(crate) fn alone_on(system: Arc<dyn System>, name: &str) -> Result<Self, NotAlone> {
        let name = system.hold(name)?;
        Ok(Self {
            name: Some(name.into()),
            ..Self::on(system)
        })
    }

    pub(crate) fn on(system: Arc<dyn System>) -> Self {
        let looks = system.clone();
        Self {
            system,
            looks: Arc::new(Looks::new(move || looks.programs())),
            taken: Arc::default(),
            name: None,
        }
    }

    pub fn list(&self, wanted: &[UsbId]) -> Result<Vec<Listed>, Failure> {
        self.system.list(wanted)
    }

    pub fn lighting(&self, spot: impl Into<Spot>) -> Result<Vec<Lighting>, Failure> {
        let spot = spot.into();
        let lamps = lamps(&self.list(&[spot.usb()])?, &spot)?;
        lighting(&*self.system, &lamps).collect()
    }

    pub fn is_taken(&self, spot: impl Into<Spot>) -> bool {
        let taken = self.taken.lock().unwrap_or_else(PoisonError::into_inner);
        has_a_part_of(&taken, &spot.into())
    }

    pub fn lease(&self, spot: impl Into<Spot>) -> Result<Lease, Taken> {
        let spot = spot.into();
        let mut taken = self.taken.lock().unwrap_or_else(PoisonError::into_inner);
        if has_a_part_of(&taken, &spot) {
            return Err(Taken);
        }
        taken.push(spot.clone());
        Ok(Lease {
            system: self.system.clone(),
            looks: self.looks.clone(),
            only: None,
            others: &[],
            not_set_is_off: Arc::default(),
            last: Mutex::new(None),
            signs: Signs::default(),
            owner: Arc::new(Owner {
                spot,
                has_a_port: AtomicBool::new(false),
                taken: self.taken.clone(),
                _name: self.name.clone(),
            }),
        })
    }
}

fn has_a_part_of(taken: &[Spot], spot: &Spot) -> bool {
    taken.iter().any(|one| one.shares_a_device_with(spot))
}

impl Drop for Owner {
    fn drop(&mut self) {
        let mut taken = self.taken.lock().unwrap_or_else(PoisonError::into_inner);
        taken.retain(|spot| *spot != self.spot);
    }
}

impl Signs {
    pub(crate) fn after<T>(&self, step: impl FnOnce() -> T) -> T {
        let done = step();
        if let Some(tells) = &self.0 {
            tells();
        }
        done
    }
}

impl OnlyPort {
    fn of(owner: &Arc<Owner>) -> Option<Self> {
        let already = owner.has_a_port.swap(true, Ordering::SeqCst);
        (!already).then(|| Self(owner.clone()))
    }
}

impl Drop for OnlyPort {
    fn drop(&mut self) {
        self.0.has_a_port.store(false, Ordering::SeqCst);
    }
}

impl Lease {
    pub fn spot(&self) -> &Spot {
        &self.owner.spot
    }

    pub fn without(self, programs: &'static [Program]) -> Self {
        Self {
            others: programs,
            ..self
        }
    }

    pub fn only(self, connection: Connection) -> Self {
        Self {
            only: Some(connection),
            ..self
        }
    }

    pub fn tells_of_each_end(self, tells: Arc<Tells>) -> Self {
        Self {
            signs: Signs(Some(tells)),
            ..self
        }
    }

    pub fn take_not_set_as_off(&self) {
        self.not_set_is_off.store(true, Ordering::SeqCst);
    }

    pub fn still_in_use(&self) -> Option<InUse> {
        let last = self.last().clone();
        let known = last.filter(Watch::knows_its_lamps)?;
        known.free().err()
    }

    fn last(&self) -> MutexGuard<'_, Option<Watch>> {
        self.last.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn open<G: Gate>(
        &self,
        checks: Checks<G, ReadOnly>,
        pace: Pace,
        stop: &Stop,
    ) -> Result<Port<G, ReadOnly>, NotOpened> {
        let spot = self.spot();
        if checks.spot() != spot {
            return Err(NotOpened::AnotherDevice);
        }
        let port = OnlyPort::of(&self.owner).ok_or(NotOpened::AlreadyOpen)?;
        let software = &checks.model().description().software;
        let software = of_the_maker(software).ok_or(NotOpened::UnknownSoftware)?;
        let listed = self.signs.after(|| self.system.list(&[spot.usb()]));
        let listed = listed.map_err(NotOpened::Failed)?;
        let only = self.only.as_ref();
        let found = find(&listed, spot.clone(), checks.collections(), only)?;
        let lamps = lamps(&listed, spot);
        let programs = [slice::from_ref(software), self.others];
        let watch = Watch::new(
            &self.system,
            &self.looks,
            programs,
            lamps,
            &self.not_set_is_off,
            &self.signs,
        );
        *self.last() = Some(watch.clone());
        watch.free().map_err(NotOpened::InUse)?;
        let handle = self.signs.after(|| {
            let handle = self.system.open(found.place())?;
            let opened = handle.describe();
            Ok((handle, opened))
        });
        let (handle, opened) = handle.map_err(NotOpened::Failed)?;
        let reports = opened.as_ref().map(|(_, reports)| reports.clone());
        let mut line = Line::new(handle, reports.unwrap_or_default(), pace, stop);
        line.keep_taken(port);
        line.gives_signs(&self.signs);
        is_what_was_found(opened.as_ref(), spot.usb(), checks.collections())?;
        Ok(Port::new(checks, line, watch))
    }
}

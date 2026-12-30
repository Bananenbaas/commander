// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Mutex, PoisonError};

use model::UsbId;

use crate::border::{Failure, Held, Line, Listed, NotAlone, System};
#[cfg(not(windows))]
use crate::elsewhere::ThisComputer;
use crate::find::find;
#[cfg(windows)]
use crate::win::ThisComputer;
use crate::{Checks, Gate, NotOpened, Pace, Port, ReadOnly, Stop};

const NAME: &str = r"Local\Commander-Devices";

#[derive(Clone)]
pub struct Devices {
    system: Arc<dyn System>,
    taken: Arc<Mutex<Vec<UsbId>>>,
    name: Option<Arc<dyn Held>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Taken;

pub struct Lease {
    system: Arc<dyn System>,
    owner: Arc<Owner>,
}

pub(crate) struct Owner {
    usb: UsbId,
    taken: Arc<Mutex<Vec<UsbId>>>,
    _name: Option<Arc<dyn Held>>,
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
        Self {
            system,
            taken: Arc::default(),
            name: None,
        }
    }

    pub fn list(&self) -> Result<Vec<Listed>, Failure> {
        self.system.list()
    }

    pub fn lease(&self, usb: UsbId) -> Result<Lease, Taken> {
        let mut taken = self.taken.lock().unwrap_or_else(PoisonError::into_inner);
        if taken.contains(&usb) {
            return Err(Taken);
        }
        taken.push(usb);
        Ok(Lease {
            system: self.system.clone(),
            owner: Arc::new(Owner {
                usb,
                taken: self.taken.clone(),
                _name: self.name.clone(),
            }),
        })
    }
}

impl Drop for Owner {
    fn drop(&mut self) {
        let mut taken = self.taken.lock().unwrap_or_else(PoisonError::into_inner);
        taken.retain(|usb| *usb != self.usb);
    }
}

impl Lease {
    pub fn usb(&self) -> UsbId {
        self.owner.usb
    }

    pub fn open<G: Gate>(
        &self,
        checks: Checks<G, ReadOnly>,
        pace: Pace,
        stop: &Stop,
    ) -> Result<Port<G, ReadOnly>, NotOpened> {
        if checks.usb() != self.usb() {
            return Err(NotOpened::AnotherDevice);
        }
        let listed = self.system.list().map_err(NotOpened::Failed)?;
        let (place, reports) = find(&listed, checks.usb(), checks.collections())?;
        let handle = self.system.open(place).map_err(NotOpened::Failed)?;
        let mut line = Line::new(handle, reports.clone(), pace, stop);
        line.keep_taken(&self.owner);
        Ok(Port::new(checks, line))
    }
}

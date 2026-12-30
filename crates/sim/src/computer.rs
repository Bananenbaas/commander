// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Mutex, PoisonError};

use hid::Devices;
use hid::border::{self, Failure, Handle, Held, Listed, NotAlone, Place, System};

use crate::Pretend;

#[derive(Clone, Default)]
pub struct Computer {
    connected: Vec<Pretend>,
    held: Names,
}

type Names = Arc<Mutex<Vec<String>>>;

struct Name {
    name: String,
    held: Names,
}

impl Computer {
    pub fn with(connected: &[Pretend]) -> Devices {
        border::devices(Arc::new(Self::new(connected)))
    }

    pub fn new(connected: &[Pretend]) -> Self {
        Self {
            connected: connected.to_vec(),
            held: Names::default(),
        }
    }

    pub fn start_a_program(&self, name: &str) -> Result<Devices, NotAlone> {
        border::devices_of_one_program(Arc::new(self.clone()), name)
    }
}

impl Held for Name {}

impl Drop for Name {
    fn drop(&mut self) {
        let mut held = self.held.lock().unwrap_or_else(PoisonError::into_inner);
        held.retain(|name| *name != self.name);
    }
}

impl System for Computer {
    fn list(&self) -> Result<Vec<Listed>, Failure> {
        let names = (0..).map(|number: usize| Place::new(number.to_string()));
        let all = names.zip(&self.connected);
        Ok(all.filter_map(|(place, one)| one.listed(place)).collect())
    }

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure> {
        let number: Option<usize> = place.text().parse().ok();
        let found = number.and_then(|number| self.connected.get(number));
        found.ok_or(Failure::Gone)?.open()
    }

    fn hold(&self, name: &str) -> Result<Box<dyn Held>, NotAlone> {
        let mut held = self.held.lock().unwrap_or_else(PoisonError::into_inner);
        if held.iter().any(|other| other == name) {
            return Err(NotAlone::OtherCopy);
        }
        held.push(name.to_string());
        Ok(Box::new(Name {
            name: name.to_string(),
            held: self.held.clone(),
        }))
    }
}

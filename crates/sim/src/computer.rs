// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;

use hid::Devices;
use hid::border::{self, Failure, Handle, Listed, Place, System};

use crate::Pretend;

pub struct Computer {
    connected: Vec<Pretend>,
}

impl Computer {
    pub fn with(connected: &[Pretend]) -> Devices {
        border::devices(Arc::new(Self {
            connected: connected.to_vec(),
        }))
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
}

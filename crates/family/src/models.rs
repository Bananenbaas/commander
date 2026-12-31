// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::RangeInclusive;
use std::sync::Arc;

use hid::{Checks, ReadOnly, Refused, Spot};
use model::{Description, Model, UsbId, WrongFile, read};

use crate::may_change::{Allowed, not_on_the_list};
use crate::{Brand, Key};

const MADE_UP: RangeInclusive<u16> = 0xff00..=0xffff;

#[macro_export]
macro_rules! files {
    ($($name:literal),* $(,)?) => {
        &[$((
            concat!("crates/", env!("CARGO_PKG_NAME"), "/models/", $name, ".toml"),
            include_str!(concat!("../models/", $name, ".toml")),
        )),*]
    };
}

#[derive(Clone, Debug)]
pub struct Models<F: Brand>(Arc<[Model<F>]>);

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NoChecks {
    NoModel,
    File(WrongFile),
    Device(Refused),
}

pub fn fits<F: Brand>(files: &[(&str, &str)], list: &[Allowed]) -> Result<(), WrongFile> {
    on_the_list::<F>(files, list).map(|_| ())
}

fn on_the_list<F: Brand>(files: &[(&str, &str)], list: &[Allowed]) -> Result<Models<F>, WrongFile> {
    each(files, |model| not_on_the_list(list, model))
}

fn each<F: Brand>(
    files: &[(&str, &str)],
    wrong: impl Fn(&Description<F>) -> Option<String>,
) -> Result<Models<F>, WrongFile> {
    let models = read(files)?;
    for ((file, _), model) in files.iter().zip(&models) {
        if let Some(what) = wrong(model.description()) {
            return Err(WrongFile::about(file, what));
        }
    }
    Ok(Models(models.into()))
}

impl<F: Brand> Models<F> {
    pub fn built_in() -> Result<Self, WrongFile> {
        on_the_list(F::FILES, F::MAY_BE_SENT_COLORS)
    }

    pub fn made_up(files: &[(&str, &str)]) -> Result<Self, WrongFile> {
        each(files, |model| {
            let real = model.usb.iter().any(|id| !MADE_UP.contains(&id.product));
            real.then(|| {
                format!(
                    "a made-up model can only have the numbers {:04x}:{:04x} to {:04x}:{:04x}, so \
                     it never fits a real device",
                    F::VENDOR,
                    MADE_UP.start(),
                    F::VENDOR,
                    MADE_UP.end()
                )
            })
        })
    }

    pub fn descriptions(&self) -> Vec<Description<F>> {
        let models = self.0.iter();
        models.map(|model| model.description().clone()).collect()
    }

    pub fn usb(&self) -> Vec<UsbId> {
        let all = self.0.iter().map(|model| &model.description().usb);
        all.flatten().copied().collect()
    }

    pub fn checks(&self, spot: impl Into<Spot>) -> Result<Checks<F::Gate, ReadOnly>, NoChecks> {
        let spot = spot.into();
        let mut all = self.0.iter();
        let found = all.find(|model| model.description().usb.contains(&spot.usb()));
        let model = found.ok_or(NoChecks::NoModel)?.clone();
        let gate = F::gate(Key::new(), model.description().variant);
        Checks::new(gate, model, spot).map_err(NoChecks::Device)
    }
}

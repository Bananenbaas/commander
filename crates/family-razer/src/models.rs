// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::RangeInclusive;
use std::sync::{Arc, LazyLock};

use hid::{Checks, ReadOnly, Refused};
use model::{Description, Family, Model, UsbId, WrongFile, read};

use crate::may_change::{MAY_BE_SENT_COLORS, May, not_on_the_list};
use crate::{Razer, RazerGate};

const MADE_UP: RangeInclusive<u16> = 0xff00..=0xffff;

macro_rules! files {
    ($($name:literal),* $(,)?) => {
        &[$((
            concat!("crates/family-razer/models/", $name, ".toml"),
            include_str!(concat!("../models/", $name, ".toml")),
        )),*]
    };
}

const FILES: &[(&str, &str)] = files!["1532-0099", "1532-0287"];

static MODELS: LazyLock<Result<Models, WrongFile>> =
    LazyLock::new(|| on_the_list(FILES, MAY_BE_SENT_COLORS));

#[derive(Clone, Debug)]
pub struct Models(Arc<[Model<Razer>]>);

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NoChecks {
    NoModel,
    File(WrongFile),
    Device(Refused),
}

pub(crate) fn on_the_list(files: &[(&str, &str)], list: &[May]) -> Result<Models, WrongFile> {
    each(files, |model| not_on_the_list(list, model))
}

fn each(
    files: &[(&str, &str)],
    wrong: impl Fn(&Description<Razer>) -> Option<String>,
) -> Result<Models, WrongFile> {
    let models = read(files)?;
    for ((file, _), model) in files.iter().zip(&models) {
        if let Some(what) = wrong(model.description()) {
            return Err(WrongFile::about(file, what));
        }
    }
    Ok(Models(models.into()))
}

impl Models {
    pub fn built_in() -> Result<Self, WrongFile> {
        MODELS.clone()
    }

    pub fn made_up(files: &[(&str, &str)]) -> Result<Self, WrongFile> {
        each(files, |model| {
            let real = model.usb.iter().any(|id| !MADE_UP.contains(&id.product));
            real.then(|| {
                format!(
                    "a made-up model can only have the numbers {:04x}:{:04x} to {:04x}:{:04x}, so \
                     it never fits a real device",
                    Razer::VENDOR,
                    MADE_UP.start(),
                    Razer::VENDOR,
                    MADE_UP.end()
                )
            })
        })
    }

    pub fn descriptions(&self) -> Vec<Description<Razer>> {
        let models = self.0.iter();
        models.map(|model| model.description().clone()).collect()
    }

    pub fn checks(&self, usb: UsbId) -> Result<Checks<RazerGate, ReadOnly>, NoChecks> {
        let mut all = self.0.iter();
        let found = all.find(|model| model.description().usb.contains(&usb));
        let model = found.ok_or(NoChecks::NoModel)?.clone();
        let gate = RazerGate::new(model.description().variant);
        Checks::new(gate, model, usb).map_err(NoChecks::Device)
    }
}

pub fn descriptions() -> Result<Vec<Description<Razer>>, WrongFile> {
    Models::built_in().map(|models| models.descriptions())
}

pub fn checks(usb: UsbId) -> Result<Checks<RazerGate, ReadOnly>, NoChecks> {
    Models::built_in().map_err(NoChecks::File)?.checks(usb)
}

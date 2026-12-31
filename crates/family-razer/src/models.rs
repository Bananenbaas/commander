// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::LazyLock;

use hid::{Checks, ReadOnly, Refused};
use model::{Description, Model, UsbId, WrongFile, read};

use crate::may_change::not_on_the_list;
use crate::{Razer, RazerGate};

macro_rules! files {
    ($($name:literal),* $(,)?) => {
        &[$((
            concat!("crates/family-razer/models/", $name, ".toml"),
            include_str!(concat!("../models/", $name, ".toml")),
        )),*]
    };
}

const FILES: &[(&str, &str)] = files!["1532-0099", "1532-0287"];

static MODELS: LazyLock<Result<Vec<Model<Razer>>, WrongFile>> = LazyLock::new(|| built_in(FILES));

pub(crate) fn built_in(files: &[(&str, &str)]) -> Result<Vec<Model<Razer>>, WrongFile> {
    let models = read(files)?;
    for ((file, _), model) in files.iter().zip(&models) {
        if let Some(what) = not_on_the_list(model.description()) {
            return Err(WrongFile::about(file, what));
        }
    }
    Ok(models)
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NoChecks {
    NoModel,
    File(WrongFile),
    Device(Refused),
}

fn models() -> Result<&'static [Model<Razer>], WrongFile> {
    match &*MODELS {
        Ok(models) => Ok(models),
        Err(wrong) => Err(wrong.clone()),
    }
}

pub fn descriptions() -> Result<Vec<Description<Razer>>, WrongFile> {
    let models = models()?.iter();
    Ok(models.map(|model| model.description().clone()).collect())
}

pub fn checks(usb: UsbId) -> Result<Checks<RazerGate, ReadOnly>, NoChecks> {
    let mut all = models().map_err(NoChecks::File)?.iter();
    let found = all.find(|model| model.description().usb.contains(&usb));
    let model = found.ok_or(NoChecks::NoModel)?.clone();
    let gate = RazerGate::new(model.description().variant);
    Checks::new(gate, model, usb).map_err(NoChecks::Device)
}

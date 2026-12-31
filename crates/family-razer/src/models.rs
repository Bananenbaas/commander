// SPDX-License-Identifier: GPL-2.0-or-later

use family::files;
use hid::{Checks, ReadOnly};
use model::{Description, UsbId, WrongFile};

use crate::{Models, NoChecks, Razer, RazerGate};

pub(crate) const FILES: &[(&str, &str)] = files!["1532-0099", "1532-0287"];

pub fn descriptions() -> Result<Vec<Description<Razer>>, WrongFile> {
    Models::built_in().map(|models| models.descriptions())
}

pub fn checks(usb: UsbId) -> Result<Checks<RazerGate, ReadOnly>, NoChecks> {
    Models::built_in().map_err(NoChecks::File)?.checks(usb)
}

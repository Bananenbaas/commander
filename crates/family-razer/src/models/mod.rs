// SPDX-License-Identifier: GPL-2.0-or-later

mod id_1532_0099;
mod id_1532_0287;

use hid::{Checks, ReadOnly, Refused};
use model::{Description, Mistake, Model, UsbId, Zone};

use crate::{Razer, RazerGate};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum NoChecks {
    NoModel,
    Description(Mistake),
    Device(Refused),
}

pub fn descriptions() -> Vec<Description<Razer>> {
    vec![id_1532_0099::description(), id_1532_0287::description()]
}

pub fn checks(usb: UsbId) -> Result<Checks<RazerGate, ReadOnly>, NoChecks> {
    let mut all = descriptions().into_iter();
    let found = all.find(|description| description.usb.contains(&usb));
    let description = found.ok_or(NoChecks::NoModel)?;
    let gate = RazerGate::new(description.variant);
    let model = Model::new(description).map_err(NoChecks::Description)?;
    Checks::new(gate, model, usb).map_err(NoChecks::Device)
}

fn zone(id: &str, label: &str, rows: (u8, u8), columns: (u8, u8)) -> Zone {
    Zone {
        id: id.into(),
        label: label.into(),
        rows,
        columns,
    }
}

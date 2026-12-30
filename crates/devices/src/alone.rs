// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::mpsc::{Receiver, RecvTimeoutError};
use std::time::Duration;

use hid::{Devices, Failure};

use crate::program::Clock;

const PATIENCE: Duration = Duration::from_secs(10);
const NO_SIDE: &str = "no devices can be found, because this program can't use the devices of \
                       this operating system yet";

pub type Take = dyn Fn() -> Result<Devices, NotAlone> + Send + Sync;

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum NotAlone {
    OtherCopy,
    NoDevices(String),
    Failed(String),
}

pub fn of_this_computer() -> Result<Devices, NotAlone> {
    Devices::of_this_computer().map_err(NotAlone::from)
}

impl From<hid::NotAlone> for NotAlone {
    fn from(why: hid::NotAlone) -> Self {
        match why {
            hid::NotAlone::OtherCopy => Self::OtherCopy,
            hid::NotAlone::Failed(Failure::NotSupported) => Self::NoDevices(NO_SIDE.into()),
            hid::NotAlone::Failed(why) => Self::Failed(format!("the name can't be taken: {why:?}")),
        }
    }
}

pub fn claim(
    take: &Take,
    clock: &Clock,
    rest: Duration,
    over: &Receiver<()>,
) -> Result<Devices, NotAlone> {
    let start = clock();
    loop {
        let taken = take();
        let waited = clock().saturating_duration_since(start);
        if !matches!(taken, Err(NotAlone::OtherCopy)) || waited >= PATIENCE {
            return taken;
        }
        if over.recv_timeout(rest) == Err(RecvTimeoutError::Disconnected) {
            return taken;
        }
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::mpsc::SyncSender;
use std::time::Duration;

use hid::{Lease, Stop};
use model::{Collection, UsbId};
use wire::{Fail, Found, Outcome, PartNow, Press, Reason, Use, Wanted};

use crate::router::Incoming;

pub const SILENCE: Duration = Duration::from_secs(1);

pub trait Maker: Send + Sync {
    fn name(&self) -> &'static str;

    fn usb(&self) -> Result<Vec<UsbId>, String>;

    fn find(&self, usb: UsbId) -> Result<Option<Arc<dyn Plugged>>, String>;
}

pub trait Plugged: Send + Sync {
    fn about(&self) -> Found;

    fn takes(&self, wanted: &Wanted) -> Result<(), Fail>;

    fn save_takes(&self) -> Option<Duration>;

    fn silence(&self) -> Duration {
        SILENCE
    }

    fn collections(&self) -> &[Collection];

    fn hold(&self, lease: Lease, life: Life) -> Box<dyn Device>;
}

pub trait Device {
    fn open(&mut self, stop: &Stop) -> Result<(), Halt>;

    fn look(&mut self) -> Result<(), Halt>;

    fn show(&mut self, wanted: &Wanted) -> Result<(), Halt>;

    fn save(&mut self, wanted: &Wanted) -> Result<Outcome, Halt>;

    fn close(&mut self);

    fn values(&self) -> Values;
}

#[derive(Clone, Debug, Default, Eq, PartialEq)]
pub struct Values {
    pub firmware: Option<String>,
    pub parts: Vec<PartNow>,
    pub no_changes: Option<Reason>,
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Halt {
    pub what: What,
    pub why: String,
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum What {
    Held(Vec<Reason>),
    Refused(Vec<Reason>, Until),
    Silent,
    Lost,
    Stopped,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Until {
    LookedAgain,
    OtherSettings,
    PluggedInAgain,
}

#[derive(Clone)]
pub struct Life {
    of: Use,
    beats: Arc<AtomicUsize>,
    to: SyncSender<Incoming>,
}

impl Life {
    pub(crate) fn new(of: Use, beats: &Arc<AtomicUsize>, to: &SyncSender<Incoming>) -> Self {
        Self {
            of,
            beats: beats.clone(),
            to: to.clone(),
        }
    }

    pub fn beats(&self) {
        self.beats.fetch_add(1, Ordering::SeqCst);
    }

    pub fn press(&self, press: Press) {
        self.beats();
        let _ = self.to.send(Incoming::Press(self.of, press));
    }
}

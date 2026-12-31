// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, BTreeSet};
use std::sync::mpsc::{RecvTimeoutError, Sender, channel};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use hid::{Devices, Listed};
use model::UsbId;

use crate::threads::start;

pub const LIST_WITHIN: Duration = Duration::from_secs(1);

#[derive(Debug, Default)]
pub struct List {
    pub all: Vec<Listed>,
    pub unknown: Vec<UsbId>,
}

pub struct Late {
    pub usb: UsbId,
    pub listed: Answer,
    pub again: bool,
}

pub type Back = Arc<dyn Fn(Late) + Send + Sync>;

type Answer = Result<Vec<Listed>, String>;

#[derive(Clone)]
pub struct Lister {
    within: Duration,
    hang: Arc<Mutex<BTreeMap<UsbId, LeftOut>>>,
}

type LeftOut = bool;

fn list(devices: Devices, wanted: &[UsbId]) -> Answer {
    let listed = devices.list(wanted).map_err(|why| format!("{why:?}"));
    drop(devices);
    listed
}

fn all_at_once(devices: &Devices, wanted: &[UsbId], within: Duration) -> Option<Answer> {
    let (to, from) = channel();
    let (breaks, devices, wanted) = (to.clone(), devices.clone(), wanted.to_vec());
    let work = move || {
        let _ = to.send(list(devices, &wanted));
    };
    let started = start("list of all", work, move |why| {
        let _ = breaks.send(Err(why));
    });
    if let Err(why) = started {
        return Some(Err(why));
    }
    match from.recv_timeout(within) {
        Ok(listed) => Some(listed),
        Err(RecvTimeoutError::Timeout) => None,
        Err(RecvTimeoutError::Disconnected) => Some(Err("the list ended without a word".into())),
    }
}

impl Lister {
    pub fn new(within: Duration) -> Self {
        Self {
            within,
            hang: Arc::default(),
        }
    }

    pub fn list(&self, devices: &Devices, wanted: &[UsbId], back: &Back) -> Result<List, String> {
        if self.hang().is_empty()
            && let Some(listed) = all_at_once(devices, wanted, self.within)
        {
            return listed.map(|all| List {
                all,
                unknown: Vec::new(),
            });
        }
        self.each_apart(devices, wanted, back)
    }

    fn hang(&self) -> MutexGuard<'_, BTreeMap<UsbId, LeftOut>> {
        self.hang.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn leaves_out(&self) -> BTreeSet<UsbId> {
        let mut hang = self.hang();
        hang.values_mut().for_each(|left_out| *left_out = true);
        hang.keys().copied().collect()
    }

    fn each_apart(&self, devices: &Devices, wanted: &[UsbId], back: &Back) -> Result<List, String> {
        let (to, from) = channel();
        let mut unknown = self.leaves_out();
        let (mut waits, mut all, mut wrong) = (BTreeSet::new(), Vec::new(), None);
        for &usb in wanted.iter().filter(|usb| !unknown.contains(usb)) {
            match self.starts(devices, usb, &to, back) {
                Ok(()) => drop(waits.insert(usb)),
                Err(why) => wrong = Some(why),
            }
        }
        let mut hears = |(usb, listed): (UsbId, Answer), waits: &mut BTreeSet<UsbId>| {
            waits.remove(&usb);
            match listed {
                Ok(listed) => all.extend(listed),
                Err(why) => wrong = Some(why),
            }
        };
        let until = Instant::now() + self.within;
        while !waits.is_empty()
            && let Ok(one) = from.recv_timeout(until.saturating_duration_since(Instant::now()))
        {
            hears(one, &mut waits);
        }
        let mut hang = self.hang();
        from.try_iter().for_each(|one| hears(one, &mut waits));
        hang.extend(waits.iter().map(|usb| (*usb, false)));
        drop(hang);
        unknown.extend(&waits);
        let unknown = unknown.into_iter().collect();
        wrong.map_or(Ok(List { all, unknown }), Err)
    }

    fn starts(
        &self,
        devices: &Devices,
        usb: UsbId,
        to: &Sender<(UsbId, Answer)>,
        back: &Back,
    ) -> Result<(), String> {
        let ends = |lister: Self, to: Sender<(UsbId, Answer)>, back: Back| {
            move |listed| {
                let mut hang = lister.hang();
                if let Some(again) = hang.remove(&usb) {
                    back(Late { usb, listed, again });
                } else {
                    let _ = to.send((usb, listed));
                }
                drop(hang);
            }
        };
        let done = ends(self.clone(), to.clone(), back.clone());
        let broke = ends(self.clone(), to.clone(), back.clone());
        let devices = devices.clone();
        let work = move || done(list(devices, &[usb]));
        start("list of one", work, move |why| broke(Err(why)))
    }
}

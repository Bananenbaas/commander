// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::mpsc::{Receiver, Sender, SyncSender, channel};
use std::time::{Duration, Instant};

use hid::{Devices, Stop};
use model::UsbId;
use wire::{Outcome, Use, Wanted};

use crate::maker::{Device, Halt, Life, Plugged, Values, What};
use crate::router::Incoming;
use crate::threads::start;
use crate::writes::Writing;

pub enum Job {
    Open(Stop, Option<Wanted>),
    Show(Wanted),
    Look,
    Save(Wanted, Writing),
}

#[derive(Debug)]
pub struct Done {
    pub result: Result<Option<Outcome>, Halt>,
    pub values: Values,
}

pub struct Worker {
    pub number: u64,
    pub usb: UsbId,
    pub doing: Option<Doing>,
    pub ended_at: Option<Instant>,
    jobs: Option<Sender<Job>>,
    stop: Stop,
    beats: Arc<AtomicUsize>,
}

pub struct Doing {
    pub saves: bool,
    pub since: Instant,
    pub late: bool,
    heard_at: Instant,
    beats: usize,
}

pub struct Start<'a> {
    pub number: u64,
    pub usb: UsbId,
    pub of: Use,
    pub plugged: &'a Arc<dyn Plugged>,
    pub devices: &'a Devices,
    pub to: &'a SyncSender<Incoming>,
}

impl Worker {
    pub fn start(with: &Start) -> Result<Self, String> {
        let (jobs, from) = channel();
        let beats = Arc::default();
        let life = Life::new(with.of, &beats, with.to);
        let (number, usb) = (with.number, with.usb);
        let (plugged, devices) = (with.plugged.clone(), with.devices.clone());
        let (to, breaks) = (with.to.clone(), with.to.clone());
        let work = move || {
            work_on(
                number,
                devices,
                usb,
                |lease| plugged.hold(lease, life),
                &from,
                &to,
            );
            let _ = to.send(Incoming::Over(number));
        };
        start("device", work, move |why| {
            let _ = breaks.send(Incoming::Broke(number, why));
        })?;
        Ok(Self {
            number,
            usb,
            doing: None,
            ended_at: None,
            jobs: Some(jobs),
            stop: Stop::new(),
            beats,
        })
    }

    pub fn is_idle(&self) -> bool {
        self.doing.is_none() && self.jobs.is_some()
    }

    pub fn saves(&self) -> bool {
        self.doing.as_ref().is_some_and(|doing| doing.saves)
    }

    pub fn opens(&mut self, wanted: Option<Wanted>, now: Instant) {
        self.stop = Stop::new();
        self.does(Job::Open(self.stop.clone(), wanted), now);
    }

    pub fn does(&mut self, job: Job, now: Instant) {
        self.doing = Some(Doing {
            saves: matches!(job, Job::Save(..)),
            since: now,
            late: false,
            heard_at: now,
            beats: self.beats.load(Ordering::SeqCst),
        });
        if let Some(jobs) = &self.jobs {
            let _ = jobs.send(job);
        }
    }

    pub fn end(&mut self, now: Instant) {
        self.stop.stop();
        self.jobs = None;
        self.ended_at.get_or_insert(now);
    }

    pub fn gets_late(&mut self, now: Instant, most: Duration) -> bool {
        let beats = self.beats.load(Ordering::SeqCst);
        let Some(doing) = &mut self.doing else {
            return false;
        };
        if doing.beats != beats {
            doing.beats = beats;
            doing.heard_at = now;
        }
        let quiet = now.saturating_duration_since(doing.heard_at) >= most;
        if doing.saves || doing.late || !quiet {
            return false;
        }
        doing.late = true;
        self.stop.give_up();
        true
    }
}

impl Drop for Worker {
    fn drop(&mut self) {
        self.stop.stop();
    }
}

fn work_on(
    number: u64,
    devices: Devices,
    usb: UsbId,
    hold: impl FnOnce(hid::Lease) -> Box<dyn Device>,
    jobs: &Receiver<Job>,
    to: &SyncSender<Incoming>,
) {
    let mut device = devices.lease(usb).ok().map(hold);
    drop(devices);
    let mut stop = Stop::new();
    for job in jobs {
        if let Job::Open(fresh, _) = &job {
            stop = fresh.clone();
        }
        let done = match &mut device {
            Some(device) => done(&mut **device, job, &stop),
            None => Done {
                result: Err(taken()),
                values: Values::default(),
            },
        };
        if to.send(Incoming::Done(number, done)).is_err() {
            return;
        }
    }
}

fn done(device: &mut dyn Device, job: Job, stop: &Stop) -> Done {
    let mut result = does(device, job);
    if result.is_ok() && stop.gave_up() {
        result = Err(Halt {
            what: What::Stopped,
            why: "it took too long".into(),
        });
    }
    if result.is_err() {
        device.close();
    }
    Done {
        result,
        values: device.values(),
    }
}

fn does(device: &mut dyn Device, job: Job) -> Result<Option<Outcome>, Halt> {
    match job {
        Job::Open(stop, wanted) => {
            device.open(&stop)?;
            wanted.map_or(Ok(()), |wanted| device.show(&wanted))?;
        }
        Job::Show(wanted) => device.show(&wanted)?,
        Job::Look => device.look()?,
        Job::Save(wanted, _writing) => return device.save(&wanted).map(Some),
    }
    Ok(None)
}

fn taken() -> Halt {
    Halt {
        what: What::Silent,
        why: "an earlier use of the device isn't closed".into(),
    }
}

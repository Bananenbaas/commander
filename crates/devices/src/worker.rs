// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::mpsc::{Receiver, Sender, SyncSender, channel};
use std::time::Instant;

use hid::{Devices, Stop, works_on};
use wire::{Count, Outcome};

use crate::job::{Done, Job, Over, Start, Turn};
use crate::maker::{Device, Halt, Life, Values, What};
use crate::outbox::Heard;
use crate::program::Clock;
use crate::router::Incoming;
use crate::threads::{caught, start};

pub struct Thread {
    jobs: Option<Sender<(Job, Turn)>>,
    stop: Stop,
    turn: Turn,
    saves: Option<Count>,
}

pub struct Jobs {
    from: Receiver<(Job, Turn)>,
    heard: Heard,
}

impl Jobs {
    fn next(&self) -> Option<(Job, Turn)> {
        self.from.recv().ok()
    }

    #[cfg(test)]
    pub fn waiting(&self) -> Option<(Job, Turn)> {
        self.from.try_recv().ok()
    }

    pub fn begins(&self, turn: &Turn, clock: impl FnOnce() -> Instant) -> bool {
        self.heard.lets(|| turn.begins(clock))
    }
}

impl Thread {
    pub fn with_jobs(heard: Heard) -> (Self, Jobs, Stop) {
        let (jobs, from) = channel();
        let stop = Stop::new();
        let thread = Self {
            jobs: Some(jobs),
            stop: stop.clone(),
            turn: Turn::default(),
            saves: None,
        };
        (thread, Jobs { from, heard }, stop)
    }

    pub fn start(
        with: Start,
        devices: Devices,
        clock: Arc<Clock>,
        to: &SyncSender<Incoming>,
        heard: Heard,
    ) -> Result<Self, String> {
        let (thread, jobs, stop) = Self::with_jobs(heard);
        let Start {
            number,
            spot,
            of,
            connection,
            plugged,
            beats,
        } = with;
        let life = Life::new(of, &beats, to);
        let to = to.clone();
        let work = move || {
            let lease = devices.lease(spot.clone()).ok();
            let lease = lease.map(|lease| lease.only(connection));
            let works = || {
                let mut device = lease.map(|lease| plugged.hold(lease, life));
                while let Some((job, turn)) = jobs.next() {
                    if !jobs.begins(&turn, &*clock) {
                        continue;
                    }
                    let done = device
                        .as_mut()
                        .map_or_else(taken, |device| done(&mut **device, job, &stop));
                    if to.send(Incoming::Done(number, done)).is_err() {
                        return;
                    }
                }
            };
            let broke = caught(|| works_on(Some(spot.usb()), works));
            let over = Over {
                closed: !devices.is_taken(spot),
                broke: broke.err(),
            };
            let _ = to.send(Incoming::Over(number, over));
        };
        start("device", work, drop)?;
        Ok(thread)
    }

    pub fn does(&mut self, job: Job, turn: Turn) {
        self.turn = turn.clone();
        self.saves = if let Job::Save(_, id) = &job {
            Some(*id)
        } else {
            None
        };
        if let Some(jobs) = &self.jobs {
            let _ = jobs.send((job, turn));
        }
    }

    pub fn end(&mut self) {
        self.turn.is_called_off();
        self.stop.stop();
        self.jobs = None;
    }

    pub fn writes(&self) -> Option<Count> {
        self.saves.filter(|_| self.turn.begun_at().is_some())
    }

    pub fn writes_since(&self) -> Option<Instant> {
        self.saves.and_then(|_| self.turn.begun_at())
    }

    pub fn is_done(&mut self) {
        self.saves = None;
    }
}

impl Drop for Thread {
    fn drop(&mut self) {
        self.end();
    }
}

pub fn done(device: &mut dyn Device, job: Job, stop: &Stop) -> Done {
    let result = does(device, job, stop);
    if result.is_err() {
        device.close();
    }
    Done {
        result,
        values: device.values(),
    }
}

fn does(device: &mut dyn Device, job: Job, stop: &Stop) -> Result<Option<Outcome>, Halt> {
    match job {
        Job::Open(wanted) => {
            device.open(stop)?;
            let wanted = wanted.filter(|_| device.values().no_changes.is_none());
            wanted.map_or(Ok(()), |wanted| device.show(&wanted))?;
        }
        Job::Show(wanted) => device.show(&wanted)?,
        Job::Look => device.look()?,
        Job::Save(wanted, _) => return device.save(&wanted).map(Some),
    }
    Ok(None)
}

fn taken() -> Done {
    Done {
        result: Err(Halt {
            what: What::Silent,
            why: "an earlier use of the device isn't closed".into(),
        }),
        values: Values::default(),
    }
}

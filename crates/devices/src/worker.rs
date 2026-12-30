// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::mpsc::{Receiver, Sender, SyncSender, channel};

use hid::{Devices, Stop};
use wire::{Count, Outcome};

use crate::job::{Done, Job, Over, Start, Turn};
use crate::maker::{Device, Halt, Life, Values, What};
use crate::program::Clock;
use crate::router::Incoming;
use crate::threads::{caught, start};

pub struct Thread {
    jobs: Option<Sender<(Job, Turn)>>,
    stop: Stop,
    turn: Turn,
    saves: Option<Count>,
}

impl Thread {
    pub fn with_jobs() -> (Self, Receiver<(Job, Turn)>, Stop) {
        let (jobs, from) = channel();
        let stop = Stop::new();
        let thread = Self {
            jobs: Some(jobs),
            stop: stop.clone(),
            turn: Turn::default(),
            saves: None,
        };
        (thread, from, stop)
    }

    pub fn start(
        with: Start,
        devices: Devices,
        clock: Arc<Clock>,
        to: &SyncSender<Incoming>,
    ) -> Result<Self, String> {
        let (thread, from, stop) = Self::with_jobs();
        let Start {
            number,
            usb,
            of,
            plugged,
            beats,
        } = with;
        let life = Life::new(of, &beats, to);
        let to = to.clone();
        let work = move || {
            let lease = devices.lease(usb).ok();
            let broke = caught(|| {
                let mut device = lease.map(|lease| plugged.hold(lease, life));
                for (job, turn) in &from {
                    if !turn.begins(clock()) {
                        continue;
                    }
                    let done = device
                        .as_mut()
                        .map_or_else(taken, |device| done(&mut **device, job, &stop));
                    if to.send(Incoming::Done(number, done)).is_err() {
                        return;
                    }
                }
            });
            let over = Over {
                closed: !devices.is_taken(usb),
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

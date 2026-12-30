// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::mpsc::{Receiver, Sender, SyncSender, channel};

use hid::{Devices, Stop};
use wire::Outcome;

use crate::job::{Done, Job, Over, Start};
use crate::maker::{Device, Halt, Life, Values, What};
use crate::router::Incoming;
use crate::threads::{caught, start};

pub struct Thread {
    jobs: Option<Sender<(Job, Stop)>>,
    stop: Stop,
}

impl Thread {
    pub fn start(with: Start, devices: Devices, to: &SyncSender<Incoming>) -> Result<Self, String> {
        let (jobs, from) = channel();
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
                let device = lease.map(|lease| plugged.hold(lease, life));
                work_on(number, device, &from, &to);
            });
            let over = Over {
                closed: !devices.is_taken(usb),
                broke: broke.err(),
            };
            let _ = to.send(Incoming::Over(number, over));
        };
        start("device", work, drop)?;
        Ok(Self {
            jobs: Some(jobs),
            stop: Stop::new(),
        })
    }

    pub fn does(&mut self, job: Job) {
        if matches!(job, Job::Open(_)) {
            self.stop = Stop::new();
        }
        if let Some(jobs) = &self.jobs {
            let _ = jobs.send((job, self.stop.clone()));
        }
    }

    pub fn end(&mut self) {
        self.stop.stop();
        self.jobs = None;
    }

    pub fn give_up(&self) {
        self.stop.give_up();
    }
}

impl Drop for Thread {
    fn drop(&mut self) {
        self.stop.stop();
    }
}

fn work_on(
    number: u64,
    mut device: Option<Box<dyn Device>>,
    jobs: &Receiver<(Job, Stop)>,
    to: &SyncSender<Incoming>,
) {
    for (job, stop) in jobs {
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

pub fn done(device: &mut dyn Device, job: Job, stop: &Stop) -> Done {
    let mut result = does(device, job, stop);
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

fn does(device: &mut dyn Device, job: Job, stop: &Stop) -> Result<Option<Outcome>, Halt> {
    match job {
        Job::Open(wanted) => {
            device.open(stop)?;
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

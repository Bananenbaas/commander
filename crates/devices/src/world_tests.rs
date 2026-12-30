// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering::SeqCst};
use std::sync::mpsc::Receiver;
use std::time::{Duration, Instant};

use hid::{Devices, Lease, Listed, Reports, Stop};
use model::UsbId;
use sim::{Computer, Pretend};
use wire::{Access, Count, Fail, Found, Kind, Outcome, Reason, Use, Wanted};

use crate::job::{Done, Job, Over, Start, Turn};
use crate::maker::{Device, Halt, Life, Maker, Plugged, Until, Values, What};
use crate::router::Incoming;
use crate::worker::{Thread, done};

pub const SAVE: Duration = Duration::from_secs(20);
pub const USBS: [UsbId; 2] = [usb(1), usb(2)];

const fn usb(product: u16) -> UsbId {
    UsbId { vendor: 7, product }
}

pub struct Chance(pub u64);

impl Chance {
    pub fn below(&mut self, most: u64) -> u64 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        self.0 % most
    }

    pub fn once_in(&mut self, times: u64) -> bool {
        self.below(times) == 0
    }

    pub fn at(&mut self, length: usize) -> usize {
        usize::try_from(self.below(length as u64)).unwrap()
    }
}

pub struct Pads;

struct Pad(UsbId);

impl Maker for Pads {
    fn name(&self) -> &'static str {
        "pad"
    }

    fn find(&self, usb: UsbId) -> Result<Option<Arc<dyn Plugged>>, String> {
        let pad: Arc<dyn Plugged> = Arc::new(Pad(usb));
        Ok(USBS.contains(&usb).then_some(pad))
    }
}

pub fn can_save(usb: UsbId) -> bool {
    usb == USBS[1]
}

impl Plugged for Pad {
    fn about(&self) -> Found {
        Found {
            key: self.0.product.to_string(),
            family: "pad".into(),
            name: "Pad".into(),
            kind: Kind::Keypad,
            usb: "0007:0001".into(),
            access: Access::Write,
            software: None,
            parts: Vec::new(),
        }
    }

    fn takes(&self, _: &Wanted) -> Result<(), Fail> {
        Ok(())
    }

    fn save_takes(&self) -> Option<Duration> {
        can_save(self.0).then_some(SAVE)
    }

    fn is_there_twice(&self, listed: &[Listed]) -> bool {
        listed.len() > 1
    }

    fn hold(&self, _: Lease, _: Life) -> Box<dyn Device> {
        panic!("the model has threads of its own")
    }
}

pub struct Thing {
    pub usb: UsbId,
    copies: [Pretend; 2],
    pub there: [bool; 2],
    pub connection: [u64; 2],
    pub held: Option<Reason>,
    pub left_open: usize,
}

pub struct Pc {
    pub devices: Devices,
    pub things: [Thing; 2],
    pub trouble: u64,
}

impl Pc {
    pub fn new() -> Self {
        let things = USBS.map(|usb| Thing {
            usb,
            copies: [(); 2].map(|()| Pretend::new(usb, 0, Reports::default())),
            there: [true, false],
            connection: [0; 2],
            held: None,
            left_open: 0,
        });
        let all: Vec<Pretend> = things.iter().flat_map(|one| one.copies.clone()).collect();
        for thing in &things {
            thing.copies[1].unplug();
        }
        Self {
            devices: Computer::new(&all).devices(),
            things,
            trouble: 0,
        }
    }

    pub fn list(&self) -> Vec<Listed> {
        self.devices.list().unwrap()
    }

    pub fn thing(&self, usb: UsbId) -> &Thing {
        self.things.iter().find(|one| one.usb == usb).unwrap()
    }
}

impl Thing {
    pub fn plugs(&mut self, copy: usize, there: bool) {
        if self.there[copy] == there {
            return;
        }
        self.there[copy] = there;
        if there {
            self.connection[copy] += 1;
            self.copies[copy].plug_in();
        } else {
            self.copies[copy].unplug();
        }
    }
}

pub struct Hand {
    pub of: Use,
    pub usb: UsbId,
    pub thread: Thread,
    jobs: Receiver<(Job, Turn)>,
    stop: Stop,
    beats: Arc<AtomicUsize>,
    pub doing: Option<Work>,
    pub done: Option<Done>,
    pub open: Option<(usize, u64)>,
    pub ended: bool,
    pub hangs: bool,
    shown: Option<Count>,
    pub told: Option<Count>,
    pub opened: bool,
    pub wrote: Option<Count>,
}

pub struct Work {
    job: Job,
    pub saves: Option<Count>,
    left: u64,
}

pub enum Step {
    Nothing,
    Begins(&'static str, Option<Count>),
    Wrote(Count, bool),
    Tells(Incoming),
}

struct Played<'a> {
    open: &'a mut Option<(usize, u64)>,
    shown: &'a mut Option<Count>,
    thing: &'a mut Thing,
    stop: Stop,
    fate: Option<What>,
    bad_close: bool,
}

impl Hand {
    pub fn new(start: &Start) -> Self {
        let (thread, jobs, stop) = Thread::with_jobs();
        Self {
            of: start.of,
            usb: start.usb,
            thread,
            jobs,
            stop,
            beats: start.beats.clone(),
            doing: None,
            done: None,
            open: None,
            ended: false,
            hangs: false,
            shown: None,
            told: None,
            opened: false,
            wrote: None,
        }
    }

    pub fn goes_on(&mut self, number: u64, pc: &mut Pc, chance: &mut Chance, now: Instant) -> Step {
        let trouble = pc.trouble;
        let thing = pc.things.iter_mut().find(|one| one.usb == self.usb);
        let thing = thing.unwrap();
        if self.hangs {
            return Step::Nothing;
        }
        if let Some(done) = self.done.take() {
            self.told = done.result.as_ref().ok().and(self.shown);
            return Step::Tells(Incoming::Done(number, done));
        }
        let Some(mut work) = self.doing.take() else {
            let Ok((job, turn)) = self.jobs.try_recv() else {
                return self.ends(number, thing, trouble > 0 && chance.once_in(80));
            };
            let (what, saves) = match &job {
                Job::Open(_) => ("open", None),
                Job::Show(_) => ("show", None),
                Job::Look => ("look", None),
                Job::Save(wanted, _) => ("save", Some(wanted.rev)),
            };
            if !turn.begins(now) {
                return Step::Nothing;
            }
            let left = chance.below(4);
            self.doing = Some(Work { job, saves, left });
            return Step::Begins(what, saves);
        };
        if work.left > 0 && (work.saves.is_some() || !self.stop.is_stopped()) {
            work.left -= 1;
            self.beats.fetch_add(1, SeqCst);
            self.doing = Some(work);
            return Step::Nothing;
        }
        let bad = trouble > 0 && chance.once_in(trouble);
        if bad && chance.once_in(4) {
            self.doing = Some(work);
            self.left_behind(thing, false);
            let over = Over {
                closed: thing.left_open == 0,
                broke: Some("it broke".into()),
            };
            return Step::Tells(Incoming::Over(number, over));
        }
        let fate = bad.then(|| match chance.below(8) {
            0 => What::Lost,
            1 => What::Refused(vec![Reason::Firmware {}], Until::PluggedInAgain),
            2 => What::Refused(Vec::new(), Until::OtherSettings),
            3 => What::Refused(vec![Reason::Shape {}], Until::LookedAgain),
            _ => What::Silent,
        });
        self.opened = matches!(work.job, Job::Open(_));
        let mut played = Played {
            open: &mut self.open,
            shown: &mut self.shown,
            thing,
            stop: self.stop.clone(),
            fate,
            bad_close: trouble > 0 && chance.once_in(80),
        };
        let done = done(&mut played, work.job, &self.stop);
        self.wrote = work.saves;
        let stored = matches!(done.result, Ok(Some(Outcome::Stored)));
        self.done = Some(done);
        work.saves
            .map_or(Step::Nothing, |rev| Step::Wrote(rev, stored))
    }

    fn ends(&mut self, number: u64, thing: &mut Thing, badly: bool) -> Step {
        if !self.ended {
            return Step::Nothing;
        }
        self.left_behind(thing, badly);
        let over = Over {
            closed: thing.left_open == 0,
            broke: None,
        };
        Step::Tells(Incoming::Over(number, over))
    }

    fn left_behind(&mut self, thing: &mut Thing, badly: bool) {
        if self.open.take().is_some() && badly {
            thing.left_open += 1;
        }
    }
}

fn halt(what: What) -> Result<(), Halt> {
    Err(Halt {
        what,
        why: "a test".into(),
    })
}

impl Played<'_> {
    fn is_there(&self) -> Result<(), Halt> {
        let there = |&(copy, connection): &(usize, u64)| {
            self.thing.there[copy] && self.thing.connection[copy] == connection
        };
        let there = self.open.as_ref().is_some_and(there);
        if there { Ok(()) } else { halt(What::Lost) }
    }

    fn is_free(&mut self) -> Result<(), Halt> {
        self.is_there()?;
        let held = self.thing.held.clone();
        held.map_or(Ok(()), |reason| halt(What::Held(vec![reason])))?;
        self.fate.take().map_or(Ok(()), halt)
    }

    fn may_stop(&mut self) -> Result<(), Halt> {
        if self.stop.is_stopped() {
            return halt(What::Stopped);
        }
        self.is_free()
    }
}

impl Device for Played<'_> {
    fn open(&mut self, stop: &Stop) -> Result<(), Halt> {
        self.close();
        if self.thing.left_open > 0 {
            return halt(What::Silent);
        }
        let copy = match self.thing.there {
            [false, false] => return halt(What::Silent),
            [true, true] => {
                let reasons = vec![Reason::TwoAlike {}];
                return halt(What::Refused(reasons, Until::LookedAgain));
            }
            [first, _] => usize::from(!first),
        };
        *self.open = Some((copy, self.thing.connection[copy]));
        *self.shown = None;
        self.stop = stop.clone();
        self.may_stop()
    }

    fn look(&mut self) -> Result<(), Halt> {
        self.is_free()
    }

    fn show(&mut self, wanted: &Wanted) -> Result<(), Halt> {
        self.may_stop()?;
        *self.shown = Some(wanted.rev);
        Ok(())
    }

    fn save(&mut self, wanted: &Wanted) -> Result<Outcome, Halt> {
        self.is_there()?;
        match self.fate.take() {
            None => {
                *self.shown = Some(wanted.rev);
                Ok(Outcome::Stored)
            }
            Some(What::Silent) => Ok(Outcome::PutBack),
            Some(what) => halt(what).map(|()| Outcome::Unknown),
        }
    }

    fn close(&mut self) {
        if self.open.take().is_some() && self.bad_close {
            self.thing.left_open += 1;
        }
    }

    fn values(&self) -> Values {
        Values::default()
    }
}

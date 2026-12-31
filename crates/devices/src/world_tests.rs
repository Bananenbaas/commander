// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering::SeqCst};
use std::time::{Duration, Instant};

use hid::{Connection, Devices, Lease, Listed, NotOpened, Reports, Spot, Stop};
use model::{Collection, UsbId};
use sim::{Computer, Pretend};
use wire::{Access, Count, Fail, Found, Kind, Outcome, Reason, Unit, Use, Wanted};

use crate::job::{Done, Job, Over, Start, Turn};
use crate::maker::{Device, Halt, Life, Maker, Plugged, Until, Values, What};
use crate::outbox::Heard;
use crate::router::Incoming;
use crate::worker::{Jobs, Thread, done};

pub const SAVE: Duration = Duration::from_secs(20);
pub const USBS: [UsbId; 3] = [usb(1), usb(2), usb(3)];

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

struct Pad(UsbId, Vec<Collection>);

impl Maker for Pads {
    fn name(&self) -> &'static str {
        "pad"
    }

    fn usb(&self) -> Result<Vec<UsbId>, String> {
        Ok(USBS.to_vec())
    }

    fn find(&self, usb: UsbId) -> Result<Option<Arc<dyn Plugged>>, String> {
        let pad: Arc<dyn Plugged> = Arc::new(Pad(usb, collections()));
        Ok(USBS.contains(&usb).then_some(pad))
    }
}

pub fn can_save(usb: UsbId) -> bool {
    usb != USBS[0]
}

pub fn has_unknown_firmware(usb: UsbId) -> bool {
    usb == USBS[2]
}

impl Plugged for Pad {
    fn about(&self) -> Found {
        Found {
            key: self.0.product.to_string(),
            family: "pad".into(),
            maker: "Pads".into(),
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

    fn collections(&self) -> &[Collection] {
        &self.1
    }

    fn hold(&self, _: Lease, _: Life) -> Box<dyn Device> {
        panic!("the model has threads of its own")
    }
}

fn collections() -> Vec<Collection> {
    vec![Collection {
        interface: Some(0),
        usages: vec![(1, 0)],
        feature: 91,
        numbered: false,
    }]
}

pub struct Thing {
    pub usb: UsbId,
    copies: [Pretend; 2],
    listed: [Vec<Listed>; 2],
    pub there: [bool; 2],
    pub connection: [u64; 2],
    pub hides: [bool; 2],
    pub held: Option<Reason>,
    pub left_open: usize,
    pub unknown_firmware: [bool; 2],
    pub was_changed: bool,
}

pub struct Pc {
    pub devices: Devices,
    pub things: [Thing; 3],
    firmware: BTreeMap<Unit, bool>,
    pub trouble: u64,
}

impl Pc {
    pub fn new(second_is_odd: bool) -> Self {
        let copy = |usb, is_odd: bool| {
            let reports = Reports {
                usage: (1, u16::from(is_odd)),
                feature: 91,
                ..Reports::default()
            };
            let copy = Pretend::new(usb, 0, reports);
            copy.has_lamps();
            copy
        };
        let mut things = USBS.map(|usb| Thing {
            usb,
            copies: [copy(usb, false), copy(usb, second_is_odd)],
            listed: [Vec::new(), Vec::new()],
            there: [true, false],
            connection: [0; 2],
            hides: [false; 2],
            held: None,
            left_open: 0,
            unknown_firmware: [has_unknown_firmware(usb); 2],
            was_changed: false,
        });
        let all: Vec<Pretend> = things.iter().flat_map(|one| one.copies.clone()).collect();
        let devices = Computer::new(&all).devices();
        for thing in &mut things {
            for copy in 0..2 {
                thing.copies[1 - copy].unplug();
                let listed = devices.list(&[thing.usb]).unwrap();
                assert_eq!(listed.len(), 2);
                thing.listed[copy] = listed;
                thing.copies[1 - copy].plug_in();
            }
            thing.copies[1].unplug();
        }
        Self {
            devices,
            things,
            firmware: BTreeMap::new(),
            trouble: 0,
        }
    }

    pub fn list(&self) -> Vec<Listed> {
        self.devices.list(&USBS).unwrap()
    }

    pub fn thing(&self, usb: UsbId) -> &Thing {
        self.things.iter().find(|one| one.usb == usb).unwrap()
    }
}

impl Thing {
    pub fn hides_or_shows_a_part(&mut self, copy: usize) {
        self.hides[copy] = !self.hides[copy];
        if self.hides[copy] {
            self.copies[copy].hides_its_lamps();
        } else {
            self.copies[copy].has_lamps();
        }
    }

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

    pub fn is_updated_out_of_sight(&mut self) {
        self.plugs(0, false);
        if has_unknown_firmware(self.usb) {
            self.unknown_firmware[0] = !self.unknown_firmware[0];
        }
        self.plugs(0, true);
    }
}

pub struct Hand {
    pub of: Use,
    pub usb: UsbId,
    pub spot: Spot,
    pub thread: Thread,
    connection: Connection,
    jobs: Jobs,
    took: Option<(Job, Turn)>,
    stop: Stop,
    beats: Arc<AtomicUsize>,
    pub doing: Option<Work>,
    pub done: Option<Done>,
    pub open: Option<(usize, u64)>,
    pub ended: bool,
    pub hangs: bool,
    shown: Option<Count>,
    pub told: Option<Count>,
    pub tried: Option<Count>,
    pub fate: Option<What>,
    pub wrote: Option<Count>,
}

pub struct Work {
    job: Job,
    pub saves: Option<Count>,
    left: u64,
}

pub enum Step {
    Nothing,
    Opened(usize),
    Begins(&'static str, Option<Count>),
    Wrote(Count, bool),
    Tells(Incoming),
}

struct Played<'a> {
    devices: &'a Devices,
    connection: &'a Connection,
    open: &'a mut Option<(usize, u64)>,
    shown: &'a mut Option<Count>,
    thing: &'a mut Thing,
    unknown_firmware: Option<bool>,
    stop: Stop,
    fate: Option<What>,
    bad_close: bool,
}

impl Hand {
    pub fn new(start: &Start, heard: &Heard) -> Self {
        let (thread, jobs, stop) = Thread::with_jobs(heard.clone());
        Self {
            of: start.of,
            usb: start.spot.usb(),
            spot: start.spot.clone(),
            thread,
            connection: start.connection.clone(),
            jobs,
            took: None,
            stop,
            beats: start.beats.clone(),
            doing: None,
            done: None,
            open: None,
            ended: false,
            hangs: false,
            shown: None,
            told: None,
            tried: None,
            fate: None,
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
            let Some((job, turn)) = self.took.take() else {
                self.took = self.jobs.waiting();
                if self.took.is_some() {
                    return Step::Nothing;
                }
                return self.ends(number, thing, trouble > 0 && chance.once_in(80));
            };
            let (what, saves) = match &job {
                Job::Open(_) => ("open", None),
                Job::Show(_) => ("show", None),
                Job::Look => ("look", None),
                Job::Save(wanted, _) => ("save", Some(wanted.rev)),
            };
            if !self.jobs.begins(&turn, || now) {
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
        let said = pc.firmware.get(&self.of.unit).copied();
        let gets_settings = said != Some(true) && thing.unknown_firmware == [false; 2];
        let fate = bad.then(|| match chance.below(8) {
            0 => What::Lost,
            1 => What::Refused(vec![Reason::NotIdentified {}], Until::PluggedInAgain),
            2 if gets_settings => What::Refused(Vec::new(), Until::OtherSettings),
            3 => What::Refused(vec![Reason::Shape {}], Until::LookedAgain),
            _ => What::Silent,
        });
        let fate = self.fate.take().or(fate);
        let opens = matches!(work.job, Job::Open(_));
        self.tried = match &work.job {
            Job::Open(wanted) => wanted.as_ref().map(|wanted| wanted.rev),
            Job::Show(wanted) | Job::Save(wanted, _) => Some(wanted.rev),
            Job::Look => self.shown,
        };
        let mut played = Played {
            open: &mut self.open,
            devices: &pc.devices,
            connection: &self.connection,
            shown: &mut self.shown,
            thing,
            unknown_firmware: said,
            stop: self.stop.clone(),
            fate,
            bad_close: trouble > 0 && chance.once_in(80),
        };
        let done = done(&mut played, work.job, &self.stop);
        if let Some(unknown) = played.unknown_firmware {
            pc.firmware.insert(self.of.unit, unknown);
        }
        self.wrote = work.saves;
        let stored = matches!(done.result, Ok(Some(Outcome::Stored)));
        self.done = Some(done);
        match (work.saves, self.open) {
            (Some(rev), _) => Step::Wrote(rev, stored),
            (None, Some((copy, _))) if opens => Step::Opened(copy),
            (None, _) => Step::Nothing,
        }
    }

    pub fn is_about_to_begin(&self) -> bool {
        !self.hangs && self.done.is_none() && self.doing.is_none()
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

    fn may_change(&mut self) -> Result<(), Halt> {
        let unknown = |(copy, connection): (usize, u64)| {
            self.thing.connection[copy] == connection && self.thing.unknown_firmware[copy]
        };
        if self.open.is_some_and(unknown) {
            self.thing.was_changed = true;
            return halt(What::Silent);
        }
        Ok(())
    }
}

impl Device for Played<'_> {
    fn open(&mut self, stop: &Stop) -> Result<(), Halt> {
        self.close();
        if self.thing.left_open > 0 {
            return halt(What::Silent);
        }
        let listed = self.devices.list(&[self.thing.usb]).unwrap();
        let only = Some(self.connection);
        let refused = |reason| halt(What::Refused(vec![reason], Until::LookedAgain));
        let found = match hid::find(&listed, self.thing.usb, &collections(), only) {
            Ok(found) => found,
            Err(NotOpened::TwoAlike) => return refused(Reason::TwoAlike {}),
            Err(NotOpened::OtherShape) => return refused(Reason::Shape {}),
            Err(_) => return halt(What::Silent),
        };
        let mut copies = self.thing.listed.iter();
        let copy = copies.position(|listed| found.is_in(listed)).unwrap();
        *self.open = Some((copy, self.thing.connection[copy]));
        *self.shown = None;
        self.stop = stop.clone();
        self.may_stop()?;
        self.unknown_firmware = Some(self.thing.unknown_firmware[copy]);
        Ok(())
    }

    fn look(&mut self) -> Result<(), Halt> {
        self.is_free()
    }

    fn show(&mut self, wanted: &Wanted) -> Result<(), Halt> {
        self.may_change()?;
        self.may_stop()?;
        *self.shown = Some(wanted.rev);
        Ok(())
    }

    fn save(&mut self, wanted: &Wanted) -> Result<Outcome, Halt> {
        self.may_change()?;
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
        let version = |unknown| if unknown { "9.9" } else { "1.0" };
        let unknown = self.unknown_firmware == Some(true);
        Values {
            firmware: self.unknown_firmware.map(version).map(Into::into),
            parts: Vec::new(),
            no_changes: unknown.then_some(Reason::Firmware {}),
        }
    }
}

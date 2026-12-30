// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeSet;
use std::ops::ControlFlow::Continue;
use std::time::{Duration, Instant};

use model::UsbId;
use wire::{
    Answer, Call, Code, Event, Fail, Level, Message, Nothing, Order, Report, Subject, Unit, Use,
};

use crate::desk::{Asked, Desk, Out};
use crate::maker::{Halt, What};
use crate::router::{Incoming, Next, Place, Router, Stage};
use crate::threads::start;
use crate::worker::{Done, Start, Worker};

const AFTER_A_LOSS: Duration = Duration::from_secs(2);
const ONE_WAKE: Duration = Duration::from_secs(10);

impl Router {
    pub(crate) fn about_devices(&mut self, call: Call, asked: Asked) -> Next {
        let now = self.now();
        match (call.of, call.order) {
            (None, Order::Sleep(_)) => {
                self.calls.insert(asked.id, None);
                self.sleeping.push(asked);
                self.asleep = true;
                self.each_desk(|desk| desk.sleeps(now))
            }
            (None, Order::Wake(_)) => {
                self.answer(Answer::to(Some(asked.id), &Nothing {}))?;
                self.wakes(now)
            }
            (None, Order::DevicesChanged(_)) => {
                self.calls.insert(asked.id, None);
                self.lost.clear();
                self.lists(Some(asked))
            }
            (Some(of), Order::Use(_)) => self.uses(of, asked, now),
            (Some(of), order) => self.about_a_device(of, order, asked, now),
            (None, order) => {
                let detail = format!("{} isn't for the program", order.name());
                self.fail(Some(asked.id), Fail::new(Code::NotAllowed, &detail))
            }
        }
    }

    fn uses(&mut self, of: Use, asked: Asked, now: Instant) -> Next {
        let asleep = self.asleep;
        let taken = match self.places.get_mut(&of.unit) {
            None => Err(Fail::new(Code::NotConnected, "no such device")),
            Some(Place { desk: Some(_), .. }) => {
                Err(Fail::new(Code::Busy, "the device is still in use"))
            }
            Some(place) => {
                let taken = self.units.take(of);
                let old = |code| Fail::new(code, "this use is older than the last one");
                taken.map_err(old).map(|()| {
                    place.desk = Some(Desk::new(of, &place.plugged, asleep, now));
                })
            }
        };
        match taken {
            Ok(()) => self.answer(Answer::to(Some(asked.id), &Nothing {})),
            Err(fail) => self.fail(Some(asked.id), fail),
        }
    }

    fn about_a_device(&mut self, of: Use, order: Order, asked: Asked, now: Instant) -> Next {
        if let Err(code) = self.units.start(of) {
            let detail = format!("{} of {}", order.name(), of.unit);
            return self.fail(Some(asked.id), Fail::new(code, &detail));
        }
        self.calls.insert(asked.id, Some(of.unit));
        let desk = self.places.get_mut(&of.unit);
        let Some(desk) = desk.and_then(|place| place.desk.as_mut()) else {
            return if let Order::Release(_) = order {
                self.answer(Answer::to(Some(asked.id), &Nothing {}))
            } else {
                let fail = Fail::new(Code::NotAllowed, "the device isn't in use");
                self.fail(Some(asked.id), fail)
            };
        };
        match order {
            Order::Release(_) => desk.release(asked, now),
            Order::Apply(wanted) => desk.apply(asked, wanted, now),
            Order::Save(wanted) => desk.save(asked, wanted),
            Order::Pause(_) => desk.pause(asked, now),
            Order::Resume(_) => desk.resume(asked, now),
            Order::Hello(_)
            | Order::Ping(_)
            | Order::Stop(_)
            | Order::Sleep(_)
            | Order::Wake(_)
            | Order::DevicesChanged(_)
            | Order::Use(_)
            | Order::Picture(_)
            | Order::Down(_)
            | Order::Read(_)
            | Order::Blob(_)
            | Order::Keep(_) => {
                let detail = format!("{} isn't for this device", order.name());
                let fail = Fail::new(Code::NotAllowed, &detail);
                return self.fail(Some(asked.id), fail);
            }
        }
        self.sends(of.unit)
    }

    fn each_desk(&mut self, mut does: impl FnMut(&mut Desk)) -> Next {
        let units: Vec<Unit> = self.places.keys().copied().collect();
        for unit in units {
            let desk = self.places.get_mut(&unit);
            if let Some(desk) = desk.and_then(|place| place.desk.as_mut()) {
                does(desk);
                self.sends(unit)?;
            }
        }
        Continue(())
    }

    pub(crate) fn wakes(&mut self, now: Instant) -> Next {
        let lately = |at: Instant| now.saturating_duration_since(at) < ONE_WAKE;
        let afresh = self.asleep || !self.woke_at.is_some_and(lately);
        self.woke_at = Some(now);
        self.asleep = false;
        for asked in std::mem::take(&mut self.sleeping) {
            let why = "the PC is awake again";
            self.fail(Some(asked.id), Fail::new(Code::NotAllowed, why))?;
        }
        self.each_desk(|desk| desk.wakes(afresh, now))?;
        self.lists(None)
    }

    pub(crate) fn sleeps(&mut self, now: Instant) -> Next {
        if self.sleeping.is_empty() {
            return Continue(());
        }
        let mut desks = self.places.values().filter_map(|p| p.desk.as_ref());
        let quiet = desks.all(|desk| desk.worker.is_none());
        let sleeping = std::mem::take(&mut self.sleeping);
        for asked in sleeping {
            if quiet {
                self.answer(Answer::to(Some(asked.id), &Nothing {}))?;
            } else if now >= asked.due {
                let why = "a device isn't closed yet";
                self.fail(Some(asked.id), Fail::new(Code::NoAnswer, why))?;
            } else {
                self.sleeping.push(asked);
            }
        }
        Continue(())
    }

    pub(crate) fn lists(&mut self, call: Option<Asked>) -> Next {
        let Some(devices) = self.devices.clone() else {
            return match call {
                Some(asked) => self.answer(Answer::to(Some(asked.id), &Nothing {})),
                None => Continue(()),
            };
        };
        if self.listing.is_some() {
            self.list_again.get_or_insert_default().extend(call);
            return Continue(());
        }
        self.listing = Some(call.into_iter().collect());
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let list = move || {
            let listed = devices.list().map_err(|why| format!("{why:?}"));
            drop(devices);
            let listed = listed.map(|all| all.iter().map(|one| one.usb).collect());
            let _ = to.send(Incoming::Listed(listed));
        };
        let started = start("list", list, move |why| {
            let _ = breaks.send(Incoming::Listed(Err(why)));
        });
        match started {
            Ok(()) => Continue(()),
            Err(why) => self.listed(Err(why)),
        }
    }

    pub(crate) fn listed(&mut self, listed: Result<Vec<UsbId>, String>) -> Next {
        let asked = self.listing.take().unwrap_or_default();
        if let Stage::Ending { .. } = self.stage {
            return Continue(());
        }
        match listed {
            Ok(all) => {
                self.is_there(&all)?;
                if !asked.is_empty() {
                    let now = self.now();
                    self.each_desk(|desk| desk.looks_again(now))?;
                }
                for asked in asked {
                    self.answer(Answer::to(Some(asked.id), &Nothing {}))?;
                }
            }
            Err(why) => {
                let text = format!("the devices can't be listed: {why}");
                self.log(Level::Warning, &text)?;
                for asked in asked {
                    self.fail(Some(asked.id), Fail::new(Code::Failed, &text))?;
                }
            }
        }
        match self.list_again.take() {
            None => Continue(()),
            Some(again) => {
                self.lists(None)?;
                if let Some(listing) = &mut self.listing {
                    *listing = again;
                }
                Continue(())
            }
        }
    }

    fn is_there(&mut self, listed: &[UsbId]) -> Next {
        let there: BTreeSet<UsbId> = listed.iter().copied().collect();
        let gone = self.places.iter().filter(|(_, p)| !there.contains(&p.usb));
        let gone: Vec<Unit> = gone.map(|(unit, _)| *unit).collect();
        for unit in gone {
            self.is_gone(unit)?;
        }
        for usb in there {
            let known = self.places.values().any(|place| place.usb == usb);
            if !known && !self.lost.contains_key(&usb) {
                self.is_new(usb)?;
            }
        }
        Continue(())
    }

    fn is_new(&mut self, usb: UsbId) -> Next {
        let mut found = None;
        for maker in &self.makers {
            match maker.find(usb) {
                Ok(plugged) => found = found.or(plugged),
                Err(why) => {
                    let text = format!("no device of {} can be used: {why}", maker.name());
                    return self.log(Level::Error, &text);
                }
            }
        }
        let Some(plugged) = found else {
            return Continue(());
        };
        let Some(unit) = self.units.add() else {
            return self.log(Level::Warning, "a device is left out: there are too many");
        };
        let report = Report::Found(plugged.about());
        let desk = None;
        self.places.insert(unit, Place { usb, plugged, desk });
        self.about_the_unit(unit, report)
    }

    fn is_gone(&mut self, unit: Unit) -> Next {
        let now = self.now();
        let place = self.places.get_mut(&unit);
        if let Some(desk) = place.and_then(|place| place.desk.as_mut()) {
            desk.is_unplugged(now);
            let worker = desk.worker.take();
            self.orphans.extend(worker);
        }
        self.sends(unit)?;
        self.places.remove(&unit);
        self.about_the_unit(unit, Report::Gone(Nothing {}))?;
        self.units.remove(unit);
        Continue(())
    }

    fn about_the_unit(&mut self, unit: Unit, report: Report) -> Next {
        let Some(n) = self.units.number(unit) else {
            return Continue(());
        };
        let subject = Subject::Unit(unit, n);
        self.send(&Message::Event(Event { subject, report }))
    }

    pub(crate) fn lists_again(&mut self, now: Instant) -> Next {
        let before = self.lost.len();
        self.lost
            .retain(|_, at| now.saturating_duration_since(*at) < AFTER_A_LOSS);
        if self.lost.len() < before {
            self.lists(None)?;
        }
        Continue(())
    }

    pub(crate) fn minds_the_calls(&mut self, now: Instant) -> Next {
        let mut late = Vec::new();
        let lists = [&mut self.listing, &mut self.list_again];
        for asked in lists.into_iter().flatten() {
            late.extend(asked.extract_if(.., |asked| now >= asked.due));
        }
        for asked in late {
            let why = "the list of devices takes long";
            self.fail(Some(asked.id), Fail::new(Code::NoAnswer, why))?;
        }
        Continue(())
    }

    pub(crate) fn starts_a_worker(&mut self, unit: Unit, now: Instant) -> Next {
        let Some(devices) = self.devices.clone() else {
            return Continue(());
        };
        let Some(place) = self.places.get_mut(&unit) else {
            return Continue(());
        };
        let busy = self.orphans.iter().any(|worker| worker.usb == place.usb);
        let Some(desk) = &mut place.desk else {
            return Continue(());
        };
        if busy || !desk.needs_a_worker(now) {
            return Continue(());
        }
        self.workers += 1;
        let started = Worker::start(&Start {
            number: self.workers,
            usb: place.usb,
            of: desk.of,
            plugged: &place.plugged,
            devices: &devices,
            to: &self.to_self,
        });
        match started {
            Ok(worker) => desk.worker = Some(worker),
            Err(why) => {
                let what = What::Silent;
                desk.halts(Halt { what, why }, now);
            }
        }
        Continue(())
    }

    fn unit_of(&self, number: u64) -> Option<Unit> {
        let is_it = |place: &Place| {
            let desk = place.desk.as_ref();
            let worker = desk.and_then(|desk| desk.worker.as_ref());
            worker.is_some_and(|worker| worker.number == number)
        };
        let mut places = self.places.iter();
        places
            .find(|(_, place)| is_it(place))
            .map(|(unit, _)| *unit)
    }

    fn desk_of(&mut self, number: u64) -> Option<(Unit, &mut Desk)> {
        let unit = self.unit_of(number)?;
        let desk = self.places.get_mut(&unit)?.desk.as_mut()?;
        Some((unit, desk))
    }

    pub(crate) fn did(&mut self, number: u64, done: Done) -> Next {
        let now = self.now();
        let Some((unit, desk)) = self.desk_of(number) else {
            return Continue(());
        };
        desk.hears(done, now);
        let lost = desk.is_lost;
        self.sends(unit)?;
        if lost {
            let usb = self.places.get(&unit).map(|place| place.usb);
            self.lost.extend(usb.map(|usb| (usb, now)));
            self.is_gone(unit)?;
        }
        Continue(())
    }

    pub(crate) fn is_over(&mut self, number: u64) -> Next {
        self.orphans.retain(|worker| worker.number != number);
        let Some(unit) = self.unit_of(number) else {
            return Continue(());
        };
        let usb = self.places.get(&unit).map(|place| place.usb);
        let devices = self.devices.as_ref();
        let closed = devices.zip(usb).is_none_or(|(d, usb)| d.lease(usb).is_ok());
        if let Some((_, desk)) = self.desk_of(number) {
            desk.is_over(closed);
        }
        self.sends(unit)
    }

    pub(crate) fn broke(&mut self, number: u64, why: &str) -> Next {
        let now = self.now();
        let Some((unit, desk)) = self.desk_of(number) else {
            self.orphans.retain(|worker| worker.number != number);
            return self.log(Level::Error, &format!("a device that is gone broke: {why}"));
        };
        desk.broke(why, now);
        desk.is_over(true);
        self.sends(unit)
    }

    pub(crate) fn sends(&mut self, unit: Unit) -> Next {
        let Some(place) = self.places.get_mut(&unit) else {
            return Continue(());
        };
        let Some(desk) = &mut place.desk else {
            return Continue(());
        };
        let of = desk.of;
        let outs = std::mem::take(&mut desk.out);
        if desk.is_closed() {
            place.desk = None;
        }
        for out in outs {
            match out {
                Out::Say(report) => {
                    if let Some(n) = self.units.number(unit) {
                        self.event(of, n, report)?;
                    }
                }
                Out::Answer(answer) => self.answer(answer)?,
                Out::Note(text) => {
                    self.log(Level::Info, &format!("{unit} is {text}"))?;
                }
                Out::List => self.lists(None)?,
            }
        }
        Continue(())
    }
}

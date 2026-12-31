// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;
use std::sync::Arc;
use std::time::{Duration, Instant};

use hid::{Listed, Spot, connection, is_there_twice};
use model::UsbId;
use wire::limits::OPEN_CALLS;
use wire::{Call, Code, Event, Fail, Level, Message, Nothing, Order, Report, Subject, Unit, Use};

use crate::desk::{Asked, Before, Desk, Out};
use crate::job::{Do, Done, Over, Start, Worker};
use crate::lister::{Late, List};
use crate::maker::{Halt, Maker, What};
use crate::router::{Place, Router, Stage};

const AFTER_A_LOSS: Duration = Duration::from_secs(2);
const ONE_WAKE: Duration = Duration::from_secs(10);
const LISTS_APART: Duration = Duration::from_millis(250);

impl Router {
    pub(crate) fn about_devices(&mut self, call: Call, asked: Asked) {
        let now = self.now;
        match (call.of, call.order) {
            (None, Order::Sleep(_)) if self.sleeping.len() >= OPEN_CALLS => {
                self.fail(Some(asked.id), too_many("sleep"));
            }
            (None, Order::Sleep(_)) => {
                self.calls.insert(asked.id, None);
                self.sleeping.push(asked);
                self.asleep = true;
                self.each_desk(|desk| desk.sleeps(now));
            }
            (None, Order::Wake(_)) => {
                self.done(asked.id);
                self.wakes();
            }
            (None, Order::DevicesChanged(changed)) => {
                self.skip = changed.skip;
                let lists = [&self.listing, &self.list_next].into_iter().flatten();
                if lists.map(Vec::len).sum::<usize>() >= OPEN_CALLS {
                    self.fail(Some(asked.id), too_many("devices_changed"));
                    return self.lists(None);
                }
                self.calls.insert(asked.id, None);
                self.lists(Some(asked));
            }
            (Some(of), Order::Use(_)) => self.uses(of, asked),
            (Some(of), order) => self.about_a_device(of, order, asked),
            (None, order) => {
                let detail = format!("{} isn't for the program", order.name());
                self.fail(Some(asked.id), Fail::new(Code::NotAllowed, &detail));
            }
        }
    }

    fn uses(&mut self, of: Use, asked: Asked) {
        let (asleep, now) = (self.asleep, self.now);
        let place = self.places.get(&of.unit);
        let before = place.map_or(Before::Closed, |place| self.before(&place.spot));
        let taken = match self.places.get_mut(&of.unit) {
            None => Err(Fail::new(Code::NotConnected, "no such device")),
            Some(Place { desk: Some(_), .. }) => {
                Err(Fail::new(Code::Busy, "the device is still in use"))
            }
            Some(place) => {
                let taken = self.units.take(of);
                let old = |code| Fail::new(code, "this use is older than the last one");
                taken.map_err(old).map(|()| {
                    place.desk = Some(Desk::new(of, &place.plugged, before, asleep, now));
                })
            }
        };
        match taken {
            Ok(()) => self.done(asked.id),
            Err(fail) => self.fail(Some(asked.id), fail),
        }
    }

    fn before(&self, spot: &Spot) -> Before {
        if self.orphans.iter().any(|worker| worker.spot == *spot) {
            Before::NotOver
        } else if self.never_closed.contains(spot) {
            Before::NeverClosed
        } else {
            Before::Closed
        }
    }

    fn about_a_device(&mut self, of: Use, order: Order, asked: Asked) {
        let now = self.now;
        if let Err(code) = self.units.start(of) {
            let detail = format!("{} of {}", order.name(), of.unit);
            return self.fail(Some(asked.id), Fail::new(code, &detail));
        }
        self.calls.insert(asked.id, Some(of.unit));
        let desk = self.places.get_mut(&of.unit);
        let Some(desk) = desk.and_then(|place| place.desk.as_mut()) else {
            return if let Order::Release(_) = order {
                self.done(asked.id);
            } else {
                let fail = Fail::new(Code::NotAllowed, "the device isn't in use");
                self.fail(Some(asked.id), fail);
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
        self.sends(of.unit);
    }

    pub(crate) fn each_desk(&mut self, mut does: impl FnMut(&mut Desk)) {
        let units: Vec<Unit> = self.places.keys().copied().collect();
        for unit in units {
            let desk = self.places.get_mut(&unit);
            if let Some(desk) = desk.and_then(|place| place.desk.as_mut()) {
                does(desk);
                self.sends(unit);
            }
        }
    }

    pub(crate) fn wakes(&mut self) {
        let now = self.now;
        let lately = |at: Instant| now.saturating_duration_since(at) < ONE_WAKE;
        let afresh = self.asleep || !self.woke_at.is_some_and(lately);
        self.woke_at = Some(now);
        self.asleep = false;
        for asked in std::mem::take(&mut self.sleeping) {
            let why = "the PC is awake again";
            self.fail(Some(asked.id), Fail::new(Code::NotAllowed, why));
        }
        self.each_desk(|desk| desk.wakes(afresh, now));
        self.lists(None);
    }

    pub(crate) fn sleeps(&mut self) {
        if self.sleeping.is_empty() {
            return;
        }
        let works = self.all_workers().next().is_some();
        for asked in std::mem::take(&mut self.sleeping) {
            if works && self.now < asked.due {
                self.sleeping.push(asked);
            } else if works {
                let why = "a device isn't closed yet";
                self.fail(Some(asked.id), Fail::new(Code::NoAnswer, why));
            } else if self.never_closed.is_empty() {
                self.done(asked.id);
            } else {
                let why = "a device can't be closed";
                self.fail(Some(asked.id), Fail::new(Code::Failed, why));
            }
        }
    }

    pub(crate) fn lists(&mut self, call: Option<Asked>) {
        if self.has_devices && matches!(self.stage, Stage::Ready) {
            self.list_next.get_or_insert_default().extend(call);
        } else if let Some(asked) = call {
            self.done(asked.id);
        }
    }

    pub(crate) fn starts_a_list(&mut self) {
        let now = self.now;
        let lately = |at| now.saturating_duration_since(at) < LISTS_APART;
        if self.listing.is_none() && !self.listed_at.is_some_and(lately) {
            self.listing = self.list_next.take();
            if self.listing.is_some() {
                self.listed_at = Some(now);
                let wanted = self.wanted();
                self.todo.push(Do::List(wanted));
            }
        }
    }

    fn wanted(&mut self) -> Vec<UsbId> {
        let (mut all, mut wrong) = (Vec::new(), Vec::new());
        for maker in &self.makers {
            match maker.usb() {
                Ok(usb) => all.extend(usb),
                Err(why) => wrong.push(not_used(&**maker, &why)),
            }
        }
        for text in wrong {
            self.log(Level::Error, &text);
        }
        all.retain(|usb| !self.skip.contains(&number(*usb)));
        all
    }

    pub(crate) fn listed(&mut self, listed: Result<List, String>) {
        let asked = self.listing.take().unwrap_or_default();
        if let Stage::Ending { .. } = self.stage {
            return;
        }
        match listed {
            Ok(List { all, unknown }) => {
                if !asked.is_empty() {
                    self.asked_late.extend(&unknown);
                }
                self.is_there(all, &|usb| unknown.contains(&usb), !asked.is_empty());
                self.are_unknown(unknown);
                for asked in asked {
                    self.done(asked.id);
                }
            }
            Err(why) => {
                let text = format!("the devices can't be listed: {why}");
                self.log(Level::Warning, &text);
                for asked in asked {
                    self.fail(Some(asked.id), Fail::new(Code::Failed, &text));
                }
            }
        }
    }

    pub(crate) fn listed_late(&mut self, late: Late) {
        let Late { usb, listed, again } = late;
        self.unknown.retain(|one| *one != usb);
        let asked = self.asked_late.remove(&usb);
        if let Stage::Ending { .. } = self.stage {
            return;
        }
        match listed {
            Ok(all) => self.is_there(all, &|one| one != usb, asked),
            Err(why) => {
                let text = format!("{} can't be listed: {why}", number(usb));
                self.log(Level::Warning, &text);
            }
        }
        if again {
            self.lists(None);
        }
    }

    fn are_unknown(&mut self, unknown: Vec<UsbId>) {
        let before = std::mem::replace(&mut self.unknown, unknown);
        let new = self.unknown.iter().filter(|usb| !before.contains(usb));
        let new: Vec<String> = new.map(|usb| number(*usb)).collect();
        if !new.is_empty() {
            let new = new.join(", ");
            let text = format!("{new} takes long to be listed, and stays as it was until then");
            self.log(Level::Warning, &text);
        }
    }

    fn is_there(&mut self, listed: Vec<Listed>, left_out: &dyn Fn(UsbId) -> bool, asked: bool) {
        let now = self.now;
        let mut there: BTreeMap<Spot, Vec<Listed>> = BTreeMap::new();
        for one in listed {
            there.entry(one.usb.into()).or_default().push(one);
        }
        let places = self.places.values();
        for place in places.filter(|place| left_out(place.spot.usb())) {
            let before = self.last_list.get(&place.spot);
            there.extend(before.map(|all| (place.spot.clone(), all.clone())));
        }
        self.lost.retain(|spot, (lost, _)| {
            let all = there.get(spot);
            left_out(spot.usb()) || all.is_some_and(|all| lost.is_in(all))
        });
        let before = std::mem::replace(&mut self.last_list, there);
        let units = self.places.iter().map(|(u, p)| (*u, p.spot.clone()));
        let units: Vec<(Unit, Spot)> = units.collect();
        for (unit, spot) in units {
            if left_out(spot.usb()) {
                continue;
            }
            let all = self.last_list.get(&spot).filter(|all| {
                let place = self.places.get(&unit);
                place.is_some_and(|place| place.connection.is_in(all))
            });
            let Some(all) = all else {
                self.is_gone(unit);
                continue;
            };
            let changed = before.get(&spot) != Some(all);
            let twice = is_there_twice(all, spot);
            let place = self.places.get_mut(&unit);
            if let Some(desk) = place.and_then(|place| place.desk.as_mut()) {
                desk.is_listed(changed, asked, now);
                desk.is_there_twice(twice, now);
                self.sends(unit);
            }
        }
        let spots: Vec<Spot> = self.last_list.keys().cloned().collect();
        for spot in spots {
            let known = self.places.values().any(|place| place.spot == spot);
            if !known && !self.lost.contains_key(&spot) {
                self.is_new(spot);
            }
        }
    }

    fn is_new(&mut self, spot: Spot) {
        let mut finds = self.makers.iter().map(|maker| maker.find(spot.usb()));
        let found = finds.find_map(|found| found.ok().flatten());
        let all = self.last_list.get(&spot).zip(found);
        let one = all.and_then(|(all, plugged)| {
            let connection = connection(all, spot.clone(), plugged.collections())?;
            Some((plugged, connection))
        });
        let Some((plugged, connection)) = one else {
            return;
        };
        let Some(unit) = self.units.add() else {
            return self.log(Level::Warning, "a device is left out: there are too many");
        };
        let report = Report::Found(plugged.about());
        let place = Place {
            spot,
            connection,
            plugged,
            desk: None,
        };
        self.places.insert(unit, place);
        self.about_the_unit(unit, report);
    }

    fn is_gone(&mut self, unit: Unit) {
        let now = self.now;
        let place = self.places.get_mut(&unit);
        if let Some(desk) = place.and_then(|place| place.desk.as_mut()) {
            desk.is_unplugged(now);
            let worker = desk.worker.take();
            self.orphans.extend(worker);
        }
        self.sends(unit);
        self.places.remove(&unit);
        self.about_the_unit(unit, Report::Gone(Nothing {}));
        self.units.remove(unit);
    }

    fn about_the_unit(&mut self, unit: Unit, report: Report) {
        if let Some(n) = self.units.number(unit) {
            let subject = Subject::Unit(unit, n);
            self.send(Message::Event(Event { subject, report }));
        }
    }

    pub(crate) fn forgets_a_loss(&mut self) {
        let (before, now) = (self.lost.len(), self.now);
        self.lost
            .retain(|_, (_, at)| now.saturating_duration_since(*at) < AFTER_A_LOSS);
        if self.lost.len() < before {
            self.lists(None);
        }
    }

    pub(crate) fn minds_the_calls(&mut self) {
        let mut late = Vec::new();
        let lists = [&mut self.listing, &mut self.list_next];
        for asked in lists.into_iter().flatten() {
            late.extend(asked.extract_if(.., |asked| self.now >= asked.due));
        }
        for asked in late {
            let why = "the list of devices takes long";
            self.fail(Some(asked.id), Fail::new(Code::NoAnswer, why));
        }
    }

    pub(crate) fn minds_the_old_ones(&mut self) {
        let now = self.now;
        let old = self.orphans.iter_mut();
        let late: Vec<_> = old.filter_map(|one| one.breaks_off_in_time(now)).collect();
        for answer in late {
            self.answer(answer);
        }
    }

    pub(crate) fn starts_a_worker(&mut self, unit: Unit) {
        let Some(place) = self.places.get_mut(&unit) else {
            return;
        };
        let Some(desk) = &mut place.desk else {
            return;
        };
        if !self.has_devices || !desk.needs_a_worker(self.now) {
            return;
        }
        self.workers += 1;
        let start = Start {
            number: self.workers,
            spot: place.spot.clone(),
            of: desk.of,
            connection: place.connection.clone(),
            plugged: place.plugged.clone(),
            beats: Arc::default(),
        };
        desk.worker = Some(Worker::new(&start));
        self.todo.push(Do::Start(start));
    }

    pub(crate) fn not_started(&mut self, number: u64, why: String) {
        let now = self.now;
        if let Some((unit, desk)) = self.desk_of(number) {
            let what = What::Silent;
            desk.worker = None;
            desk.halts(Halt { what, why }, now);
            self.sends(unit);
        }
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

    pub(crate) fn did(&mut self, number: u64, done: Done) {
        let now = self.now;
        let old = self.orphans.iter_mut().find(|old| old.number == number);
        if let Some((answer, _)) = old.and_then(|old| old.finishes(&done)) {
            self.answer(answer);
        }
        let Some((unit, desk)) = self.desk_of(number) else {
            return;
        };
        desk.hears(done, now);
        let lost = desk.is_lost;
        self.sends(unit);
        if lost {
            let place = self.places.get(&unit);
            let lost = place.map(|place| {
                let connection = place.connection.clone();
                (place.spot.clone(), (connection, now))
            });
            self.lost.extend(lost);
            self.is_gone(unit);
            self.lists(None);
        }
    }

    pub(crate) fn is_over(&mut self, number: u64, over: &Over) {
        let now = self.now;
        if let Some(at) = self.orphans.iter().position(|old| old.number == number) {
            let old = self.orphans.swap_remove(at);
            return self.old_one_is_over(old, over);
        }
        let Some(unit) = self.unit_of(number) else {
            return;
        };
        let spot = self.places.get(&unit).map(|place| place.spot.clone());
        if !over.closed {
            self.never_closed.extend(spot.clone());
        }
        let before = spot.map_or(Before::Closed, |spot| self.before(&spot));
        if let Some((_, desk)) = self.desk_of(number) {
            desk.is_over(over.broke.as_deref(), before, now);
        }
        self.sends(unit);
    }

    fn old_one_is_over(&mut self, mut old: Worker, over: &Over) {
        let now = self.now;
        if let Some(why) = &over.broke {
            self.log(Level::Error, &format!("a device that is gone broke: {why}"));
        }
        if let Some(answer) = old.breaks_off() {
            self.answer(answer);
        }
        if !over.closed {
            self.never_closed.insert(old.spot.clone());
        }
        let before = self.before(&old.spot);
        let places = self.places.iter();
        let places = places.filter(|(_, place)| place.spot == old.spot);
        let units: Vec<Unit> = places.map(|(unit, _)| *unit).collect();
        for unit in units {
            let place = self.places.get_mut(&unit);
            if let Some(desk) = place.and_then(|place| place.desk.as_mut()) {
                desk.old_one_is_over(before, now);
            }
            self.sends(unit);
        }
    }

    pub(crate) fn sends(&mut self, unit: Unit) {
        let Some(place) = self.places.get_mut(&unit) else {
            return;
        };
        let Some(desk) = &mut place.desk else {
            return;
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
                        self.event(of, n, report);
                    }
                }
                Out::Answer(answer) => self.answer(answer),
                Out::Note(text) => self.log(Level::Info, &format!("{unit} is {text}")),
                Out::List => self.lists(None),
                Out::Do(one) => self.todo.push(one),
            }
        }
    }
}

fn number(usb: UsbId) -> String {
    format!("{:04x}:{:04x}", usb.vendor, usb.product)
}

fn not_used(maker: &dyn Maker, why: &str) -> String {
    format!("no device of {} can be used: {why}", maker.name())
}

fn too_many(name: &str) -> Fail {
    let why = format!("{OPEN_CALLS} calls of {name} are open");
    Fail::new(Code::Busy, &why)
}

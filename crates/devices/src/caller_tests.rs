// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::{Duration, Instant};

use wire::{
    Call, CallName, Control, Hello, Level, Message, Nothing, Number, Order, Press, Reason, State,
    Thread, Unit, Use, Wanted, Why, Within,
};

use crate::lister::List;
use crate::maker::{Until, What};
use crate::program::Ended;
use crate::router::Incoming;
use crate::search_tests::{Asked, Check, Search, Write, count, holds};
use crate::world_tests::{Step, USBS};

const LEAST_OF_A_SAVE: Duration = Duration::from_secs(3);
const FAR: Duration = Duration::from_secs(1_000_000);

impl Search {
    pub fn step(&mut self) -> Check {
        match self.chance.below(200) {
            0..=89 => {
                let which = self.chance.at(self.hands.len().max(1));
                let number = self.hands.keys().nth(which).copied();
                number.map_or(Ok(()), |number| self.works(number))
            }
            90..=133 => self.calls_something(),
            134..=167 => self.time(),
            168..=183 => self.lists(),
            184..=189 => self.pc_changes(),
            190..=195 => {
                let hangs = self.pc.trouble > 0 && self.chance.once_in(self.pc.trouble);
                for hand in self.hands.values_mut() {
                    hand.hangs = hangs;
                }
                Ok(())
            }
            196..=198 => self.presses(),
            _ if self.chance.once_in(8) => self.goes_away(),
            _ => Ok(()),
        }
    }

    pub fn works(&mut self, number: u64) -> Check {
        let Some(hand) = self.hands.get_mut(&number) else {
            return Ok(());
        };
        let of = hand.of;
        match hand.goes_on(number, &mut self.pc, &mut self.chance, self.now) {
            Step::Nothing => Ok(()),
            Step::Opened(copy) => self.opened_its_own(number, copy),
            Step::Begins(what, saves) => {
                self.tells(|| format!("-- {what} begins for {} in thread {number}", of.unit));
                let away = self.asleep || self.ending.is_some();
                let known = self.known(number);
                let ours = known.filter(|known| known.used && !known.leaves && !known.paused);
                let twice = ours.as_ref().is_some_and(|known| known.twice);
                holds!(!away && ours.is_some(), "a {what} begins after a let go");
                holds!(
                    !twice || what == "open",
                    "a {what} begins and there are two"
                );
                let Some(rev) = saves else {
                    return Ok(());
                };
                let waits = self.calls.values().any(|asked| asked.rev == Some(rev));
                holds!(waits, "a save begins that was answered already");
                let older = self.calls.values().any(|asked| {
                    let ours = asked.name == CallName::Save && asked.of == Some(of);
                    ours && asked.rev < Some(rev) && !self.writes.contains_key(&asked.rev.unwrap())
                });
                holds!(!older, "a save begins before an older one");
                let since = self.now;
                let write = Write {
                    usb: self.units[&of.unit].usb,
                    since,
                    over: false,
                    stored: false,
                    told: false,
                };
                self.writes.insert(rev, write);
                Ok(())
            }
            Step::Wrote(rev, stored) => {
                self.tells(|| format!("-- {rev:?} is written: {stored}"));
                let write = self.writes.get_mut(&rev).unwrap();
                (write.over, write.stored) = (true, stored);
                if let Some(known) = self.known(number).filter(|_| stored) {
                    known.wanted = known.wanted.max(Some(rev));
                }
                Ok(())
            }
            Step::Tells(what) => self.hears_of_a_thread(number, what),
        }
    }

    fn hears_of_a_thread(&mut self, number: u64, what: Incoming) -> Check {
        if let Incoming::Done(_, done) = &what {
            self.tells(|| format!("-> thread {number} did it: {:?}", done.result));
        }
        let hand = self.hands.get(&number);
        let tried = hand.and_then(|hand| hand.tried);
        if let Some(rev) = hand.and_then(|hand| hand.wrote) {
            self.writes.get_mut(&rev).unwrap().told = true;
        }
        if let Incoming::Done(_, done) = &what
            && let Some(known) = self.known(number)
        {
            known.only_read = done.values.no_changes.is_some();
            if known.only_read {
                (known.kept, known.no_to) = (None, None);
            }
        }
        if let Incoming::Done(_, done) = &what
            && !self.hands.get(&number).is_some_and(|hand| hand.ended)
            && let Some(known) = self.known(number)
        {
            match done.result.as_ref().map_err(|halt| &halt.what) {
                Ok(_) => (known.tries, known.tried_at) = (0, None),
                Err(What::Held(_)) => (known.tries, known.was_held) = (0, true),
                Err(What::Refused(_, Until::OtherSettings)) => {
                    known.no_to = tried;
                    if known.wanted == tried {
                        known.tries = 9;
                    } else {
                        (known.tries, known.tried_at) = (0, None);
                    }
                }
                Err(What::Refused(_, Until::PluggedInAgain)) => known.tries = 9,
                Err(What::Refused(..) | What::Silent | What::Lost | What::Stopped) => {
                    known.tries += 1;
                }
            }
        }
        if let Incoming::Done(_, done) = &what
            && done
                .result
                .as_ref()
                .is_err_and(|halt| halt.what == What::Lost)
            && let Some(known) = self.known(number)
        {
            let (usb, copy) = (known.usb, known.copy);
            self.lost.insert(usb, (copy, self.now));
        }
        if let Incoming::Over(_, over) = &what {
            self.tells(|| format!("-> thread {number} is over: {over:?}"));
            if over.broke.is_some()
                && let Some(known) = self.known(number)
            {
                (known.tries, known.tried_at) = (0, None);
            }
            let hand = self.hands.remove(&number);
            let work = hand.and_then(|hand| hand.doing);
            if let Some(rev) = work.and_then(|work| work.saves) {
                let write = self.writes.get_mut(&rev).unwrap();
                (write.over, write.told) = (true, true);
            }
        }
        self.happens(Some(what))
    }

    pub fn calls(&mut self, order: Order, of: Option<Use>) -> Result<bool, String> {
        let name = order.name();
        let within = match self.chance.below(10) {
            0 => Within::new(1000).unwrap(),
            _ => name.within(),
        };
        let at = if self.pc.trouble > 0 && self.chance.once_in(10) {
            let ms = self.chance.below(3000);
            self.now.checked_sub(Duration::from_millis(ms)).unwrap()
        } else {
            self.now
        };
        self.calls_at(order, of, at, within)
    }

    fn calls_at(
        &mut self,
        order: Order,
        of: Option<Use>,
        at: Instant,
        within: Within,
    ) -> Result<bool, String> {
        self.id += 1;
        let (id, name) = (self.id, order.name());
        let whole = Duration::from_millis(within.get().into());
        let part = whole * 4 / 5;
        if name == CallName::Save {
            self.go
                .sends_a_save(id, self.now + whole.max(LEAST_OF_A_SAVE));
        }
        let may_wait = [
            CallName::Sleep,
            CallName::DevicesChanged,
            CallName::Release,
            CallName::Apply,
            CallName::Save,
            CallName::Pause,
        ];
        let until = if [CallName::Hello, CallName::Stop].contains(&name) {
            self.now + FAR
        } else if may_wait.contains(&name) {
            (at + part).max(self.now + Duration::from_nanos(1))
        } else {
            self.now
        };
        if name == CallName::Stop && self.ending.is_none() {
            self.ending = Some(self.now + part);
        }
        self.tells(|| format!("-> {id} {name} {of:?} {order:?}"));
        let rev = if let Order::Apply(wanted) | Order::Save(wanted) = &order {
            Some(wanted.rev)
        } else {
            None
        };
        let asked = Asked {
            name,
            of,
            rev,
            until,
        };
        self.calls.insert(id, asked);
        self.refused.clear();
        let id = count(id);
        let call = Call {
            id,
            of,
            within,
            order,
        };
        self.happens(Some(Incoming::Line(Ok(Message::Call(call)), at)))?;
        Ok(!self.refused.contains(&id.get()))
    }

    fn calls_something(&mut self) -> Check {
        if self.chance.once_in(25) {
            return self.calls_with_an_open_id();
        }
        if !self.ready && !self.claims {
            let hello = Hello {
                protocol: 1,
                log: Level::Error,
                families: vec!["pad".into()],
            };
            return self.calls(Order::Hello(hello), None).map(drop);
        }
        let times = if self.in_a_hurry { 6 } else { 1 };
        let kind = if self.is_calm() {
            9 * self.chance.below(2)
        } else {
            self.chance.below(40)
        };
        for _ in 0..times {
            if !self.over {
                self.calls_one(kind)?;
            }
        }
        Ok(())
    }

    fn calls_one(&mut self, kind: u64) -> Check {
        let nothing = Nothing {};
        match kind {
            0..=3 => return self.calls(Order::Ping(nothing), None).map(drop),
            4 | 5 => {
                let sleeps = self.calls(Order::Sleep(nothing), None)?;
                self.asleep |= sleeps && self.ready;
                return Ok(());
            }
            6..=8 => return self.wakes(),
            9..=11 => return self.calls(Order::DevicesChanged(nothing), None).map(drop),
            _ => {}
        }
        let which = self.chance.at(self.units.len().max(1));
        let Some((&unit, known)) = self.units.iter().nth(which) else {
            return Ok(());
        };
        let (used, last) = (known.used, known.r#gen);
        if !used && self.chance.once_in(2) || kind == 12 {
            return self.uses(unit);
        }
        let r#gen = if self.chance.once_in(30) { 1 } else { last };
        let of = Use {
            unit,
            r#gen: count(r#gen.max(1)),
        };
        let right = r#gen == last && used;
        match kind {
            13..=15 => {
                let done = self.calls(Order::Release(nothing), Some(of))?;
                if let Some(known) = self.units.get_mut(&unit).filter(|_| done && right) {
                    known.leaves = known.used;
                }
            }
            16 | 17 => {
                let done = self.calls(Order::Pause(nothing), Some(of))?;
                if let Some(known) = self.units.get_mut(&unit).filter(|_| done && right) {
                    known.paused = true;
                }
            }
            18..=20 => {
                self.starts_anew(Some(unit));
                let done = self.calls(Order::Resume(nothing), Some(of))?;
                if let Some(known) = self.units.get_mut(&unit).filter(|_| done && right) {
                    known.paused = false;
                }
            }
            21..=29 => return self.saves_or_applies(of, true),
            _ => return self.saves_or_applies(of, false),
        }
        Ok(())
    }

    pub fn uses(&mut self, unit: Unit) -> Check {
        let known = &self.units[&unit];
        let old = (
            known.r#gen,
            known.used,
            known.paused,
            known.rev,
            known.wanted,
            known.kept,
        );
        self.r#gen += 1;
        let (used, r#gen) = (known.used, self.r#gen);
        if used {
            let of = Use {
                unit,
                r#gen: count(r#gen),
            };
            return self.calls(Order::Use(Nothing {}), Some(of)).map(drop);
        }
        let known = self.units.get_mut(&unit).unwrap();
        (known.r#gen, known.used, known.paused) = (r#gen, true, false);
        (known.rev, known.wanted, known.said) = (None, None, None);
        (known.kept, known.no_to) = (None, None);
        let only_read = std::mem::take(&mut known.only_read);
        self.starts_anew(Some(unit));
        let of = Use {
            unit,
            r#gen: count(r#gen),
        };
        if !self.calls(Order::Use(Nothing {}), Some(of))?
            && let Some(known) = self.units.get_mut(&unit)
        {
            (
                known.r#gen,
                known.used,
                known.paused,
                known.rev,
                known.wanted,
                known.kept,
            ) = old;
            known.only_read = only_read;
        }
        Ok(())
    }

    pub fn saves_or_applies(&mut self, of: Use, saves: bool) -> Check {
        self.rev += 1;
        let back = if saves { 0 } else { self.chance.below(3) / 2 };
        let rev = count(self.rev.saturating_sub(back).max(1));
        let wanted = Wanted {
            rev,
            parts: Vec::new(),
        };
        if saves {
            return self.calls(Order::Save(wanted), Some(of)).map(drop);
        }
        let known = self.units.get_mut(&of.unit).unwrap();
        let before = known.wanted;
        let said = known.said.as_ref();
        if said.is_some_and(|said| said.state == State::Refused && said.reasons.is_empty()) {
            self.starts_anew(Some(of.unit));
        }
        let known = self.units.get_mut(&of.unit).unwrap();
        if known.used && known.r#gen == of.r#gen.get() {
            known.wanted = before.max(Some(rev));
        }
        let keeps = self.calls(Order::Apply(wanted), Some(of))?;
        let known = self.units.get_mut(&of.unit).filter(|_| keeps);
        if let Some(known) = known.filter(|known| known.used && known.r#gen == of.r#gen.get()) {
            known.kept = known.kept.max(Some(rev));
        }
        Ok(())
    }

    pub fn wakes(&mut self) -> Check {
        let slept = self.asleep;
        if self.ready {
            self.asleep = false;
        }
        self.starts_anew(None);
        for known in self.units.values_mut() {
            known.nobody_since = self.now;
        }
        let done = self.calls(Order::Wake(Nothing {}), None)?;
        self.asleep |= slept && !done;
        Ok(())
    }

    pub fn passes(&mut self, ms: u64) -> Check {
        let until = self.now + Duration::from_millis(ms);
        if ms >= 10_000 && self.ready {
            self.asleep = false;
            self.starts_anew(None);
            self.now = until;
            self.go.slept(until);
        }
        while let Some(at) = self.go.next().filter(|at| *at < until) {
            self.now = self.now.max(at);
            self.go_goes_on()?;
            if self.over {
                return Ok(());
            }
        }
        self.now = until;
        self.go_goes_on()?;
        if self.over {
            return Ok(());
        }
        self.only_time = ms < 10_000;
        self.tells(|| format!("-- {ms} ms later"));
        self.happens(None)
    }

    fn go_goes_on(&mut self) -> Check {
        self.go.hears(self.now);
        if !self.ready || self.go.asks_at.is_some_and(|at| self.now < at) {
            return Ok(());
        }
        self.go.asks_at = Some(self.now + Duration::from_secs(1));
        self.go.asks(self.id + 1);
        self.calls_at(
            Order::Ping(Nothing {}),
            None,
            self.now,
            CallName::Ping.within(),
        )
        .map(drop)
    }

    fn is_calm(&self) -> bool {
        self.calm && self.steps > 80
    }

    fn time(&mut self) -> Check {
        let calm = self.is_calm() && self.chance.once_in(4);
        let (step, times) = match self.chance.below(400) {
            0..=397 if calm => (1000, 1 + self.chance.below(12)),
            0..=199 => (self.chance.below(40), 1),
            200..=299 => (100, 1),
            300..=359 => (500 + self.chance.below(500), 1),
            360..=379 => (1000, 2),
            380..=397 => (1000, 5 + self.chance.below(30)),
            398 => (1000, 200),
            _ => (10_000 + self.chance.below(3_600_000), 1),
        };
        for _ in 0..times {
            if !self.over {
                self.passes(step)?;
            }
        }
        Ok(())
    }

    pub fn lists(&mut self) -> Check {
        if self.claims {
            (self.claims, self.ready) = (false, true);
            let devices = self.pc.devices.clone();
            self.ready = self.ending.is_none();
            return self.happens(Some(Incoming::Claimed(Ok(devices))));
        }
        if self.pc.trouble > 0 && self.chance.once_in(self.pc.trouble) {
            self.list_hangs = !self.list_hangs;
        }
        match self.listing.take() {
            Some(None) => {
                let seen = self.pc.things.iter();
                let seen = seen.map(|one| (one.usb, (one.there, one.connection, one.hides)));
                self.listing = Some(Some((self.pc.list(), seen.collect())));
                Ok(())
            }
            Some(listed) if self.list_hangs => {
                self.listing = Some(listed);
                Ok(())
            }
            Some(Some((mut all, mut seen))) => {
                let mut unknown = Vec::new();
                if self.pc.trouble > 0 && self.chance.once_in(10) {
                    let usb = USBS[self.chance.at(USBS.len())];
                    let before = self.last_list.get(&usb).copied();
                    seen.insert(usb, before.unwrap_or_default());
                    all.retain(|one| one.usb != usb);
                    unknown.push(usb);
                }
                self.tells(|| format!("-> the list: {seen:?}, unknown {unknown:?}"));
                if self.pc.trouble > 0 && self.chance.once_in(20) {
                    return self.happens(Some(Incoming::Listed(Err("a test".into()))));
                }
                let known = self.units.values_mut();
                for known in known.filter(|known| !unknown.contains(&known.usb)) {
                    let now = seen[&known.usb];
                    let said = known.said.as_ref().map(|said| &said.reasons);
                    let two = said.is_some_and(|said| said[..] == [Reason::TwoAlike {}]);
                    if self.last_list.get(&known.usb) != Some(&now) || two {
                        (known.tries, known.tried_at) = (0, None);
                    }
                    known.asked_again = true;
                    known.twice = now.0 == [true, true];
                }
                self.lost.retain(|usb, (copy, _)| seen[usb].0[*copy]);
                self.last_list = seen;
                let kept = self.units.iter();
                let kept = kept.filter(|(_, known)| unknown.contains(&known.usb));
                let kept: Vec<Unit> = kept.map(|(unit, _)| *unit).collect();
                self.happens(Some(Incoming::Listed(Ok(List { all, unknown }))))?;
                let stay = kept.iter().all(|unit| self.units.contains_key(unit));
                holds!(stay, "a device that can't be listed is gone");
                self.has_only_what_is_listed()
            }
            None => Ok(()),
        }
    }

    fn pc_changes(&mut self) -> Check {
        if self.is_calm() {
            return Ok(());
        }
        let which = self.chance.at(USBS.len());
        let (what, copy) = (self.chance.below(10), self.chance.at(2));
        let thing = &mut self.pc.things[which];
        match what {
            0 | 1 => {
                let there = thing.there[copy];
                thing.plugs(copy, !there);
            }
            2 => thing.is_updated_out_of_sight(),
            3 => thing.held = Some(Reason::WindowsLighting {}),
            4 => {
                let name = "Synapse".into();
                thing.held = Some(Reason::MakerSoftware { name });
            }
            5 | 6 => thing.held = None,
            7 | 8 => thing.hides_or_shows_a_part(copy),
            _ => {
                thing.plugs(0, true);
                thing.plugs(1, false);
            }
        }
        let (there, held) = (thing.there, thing.held.clone());
        self.tells(|| format!("-- device {which} is there {there:?}, held {held:?}"));
        Ok(())
    }

    fn presses(&mut self) -> Check {
        let which = self.chance.at(self.hands.len().max(1));
        let Some(hand) = self.hands.values().nth(which) else {
            return Ok(());
        };
        let press = Press {
            control: Control::Key,
            index: 1,
            down: true,
            at: Number::new(1).unwrap(),
        };
        self.happens(Some(Incoming::Press(hand.of, press)))
    }

    fn goes_away(&mut self) -> Check {
        let kind = self.chance.below(6);
        self.tells(|| format!("-> the end, in way {kind}"));
        if kind == 5 {
            self.nobody_reads = true;
            return Ok(());
        }
        if kind == 0 {
            let stop = wire::Stop { why: Why::Quit };
            return self.calls(Order::Stop(stop), None).map(drop);
        }
        let due = self.now + Duration::from_millis(800);
        self.ending.get_or_insert(due);
        self.happens(Some(match kind {
            1 => Incoming::End(Ended::Closed),
            2 => Incoming::End(Ended::Failed("a test".into())),
            3 => Incoming::End(Ended::TooLong),
            _ => Incoming::Fault(Thread::Reader, "a test".into()),
        }))
    }

    pub fn goes_well(&mut self, seconds: usize) -> Check {
        for _ in 0..seconds {
            for _ in 0..20 {
                let numbers: Vec<u64> = self.hands.keys().copied().collect();
                for number in numbers {
                    if !self.over {
                        self.works(number)?;
                    }
                }
                if !self.over {
                    self.lists()?;
                }
            }
            if self.over {
                return Ok(());
            }
            self.passes(1000)?;
        }
        Ok(())
    }
}

// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Duration;

use wire::{Call, CallName, Code, Fail, Message, Nothing, Order, Refused, State, Why};

use crate::router::Incoming;
use crate::search_tests::{Check, LONGEST, Search, count, holds};
use crate::world_tests::Hand;

const QUIET: Duration = Duration::from_secs(1);

impl Search {
    pub fn has_only_what_is_listed(&self) -> Check {
        for (unit, known) in &self.units {
            let there = self.last_list[&known.usb].0[known.copy];
            holds!(
                there || self.ending.is_some(),
                "{unit} stays while its device is gone"
            );
        }
        Ok(())
    }

    pub fn opened_its_own(&mut self, number: u64, copy: usize) -> Check {
        let Some(known) = self.known(number) else {
            return Ok(());
        };
        let (own, usb) = (known.copy, known.usb);
        holds!(own == copy, "a device opens that the settings aren't for");
        let there = self.pc.thing(usb).there;
        holds!(
            there != [true, true],
            "a device opens and there are two of it"
        );
        if let Some(known) = self.known(number) {
            known.twice = false;
        }
        Ok(())
    }

    pub fn rests_only_when_it_tried(&self) -> Check {
        for (unit, known) in self.units.iter().filter(|(_, known)| known.used) {
            let said = known.said.as_ref();
            let rests =
                said.is_some_and(|said| said.state == State::Refused && said.reasons.is_empty());
            let (kept, no_to) = (known.kept, known.no_to);
            let other = kept > no_to || kept.is_some() && kept == known.wanted && kept != no_to;
            holds!(
                self.over || !(rests && other),
                "{unit} said no to {no_to:?} and never tried {kept:?}"
            );
        }
        Ok(())
    }

    pub fn says_what_can_not_open(&mut self) -> Check {
        for known in self.units.values_mut() {
            let writes = |hand: &Hand| {
                let doing = hand.doing.as_ref().and_then(|work| work.saves);
                let write = doing.or(hand.wrote).and_then(|rev| self.writes.get(&rev));
                write.is_some_and(|write| !write.told && self.now < write.since + LONGEST)
            };
            let mut hands = self.hands.values().filter(|hand| hand.usb == known.usb);
            if hands.any(|hand| !hand.ended || writes(hand)) {
                known.nobody_since = self.now;
            }
        }
        if self.over || self.asleep || self.ending.is_some() {
            return Ok(());
        }
        for (unit, known) in &self.units {
            let Some(said) = known.said.as_ref().filter(|_| known.used) else {
                continue;
            };
            let opening = said.state == State::Opening;
            let nobody = !self.hands.values().any(|hand| hand.usb == known.usb);
            if nobody && self.pc.thing(known.usb).left_open > 0 {
                let tries = opening || [State::Ready, State::Held].contains(&said.state);
                holds!(!tries, "{unit} is {} and can never open", said.state);
                let mut calls = self.calls.values();
                let waits = calls.any(|asked| {
                    let work = [CallName::Apply, CallName::Save].contains(&asked.name);
                    work && asked.of.is_some_and(|of| of.unit == *unit)
                });
                holds!(!waits, "{unit} can never open and has a call that waits");
            }
            let waited = self.now.saturating_duration_since(known.nobody_since);
            let late = opening && waited > QUIET;
            holds!(
                !late,
                "{unit} is opening for {waited:?} and nobody opens it"
            );
        }
        Ok(())
    }

    pub fn threads_begin(&mut self) -> Check {
        let numbers: Vec<u64> = self.hands.keys().copied().collect();
        for number in numbers.iter().chain(&numbers) {
            if self.hands[number].is_about_to_begin() && !self.hands[number].ended {
                self.works(*number)?;
            }
        }
        Ok(())
    }

    pub fn calls_with_an_open_id(&mut self) -> Check {
        let which = self.chance.at(self.calls.len().max(1));
        let Some(&id) = self.calls.keys().nth(which) else {
            return Ok(());
        };
        for _ in 0..=self.chance.below(3) {
            let kind = self.chance.below(5);
            if self.over || !self.calls.contains_key(&id) {
                return Ok(());
            }
            self.tells(|| format!("-> {id} again, in way {kind}"));
            self.same_id = Some(id);
            let id = count(id);
            let order = match kind {
                0 => Order::Ping(Nothing {}),
                1 => Order::Sleep(Nothing {}),
                2 => Order::Stop(wire::Stop { why: Why::Quit }),
                _ => {
                    let code = [Code::BadArgs, Code::NotAllowed][self.chance.at(2)];
                    let wrong = Refused {
                        id: Some(id),
                        fail: Fail::new(code, "a broken line"),
                        is_error: false,
                    };
                    self.happens(Some(Incoming::Line(Err(wrong), self.now)))?;
                    continue;
                }
            };
            let call = Call {
                id,
                of: None,
                within: CallName::Ping.within(),
                order,
            };
            self.happens(Some(Incoming::Line(Ok(Message::Call(call)), self.now)))?;
        }
        Ok(())
    }
}
